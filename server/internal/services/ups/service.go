// Package ups supervises UPS through Network UPS Tools: the server reads each
// upsd server itself, keeps the last reading, the events and the curves, and
// knows which machines a UPS feeds.
package ups

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/logging"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/nutclient"
	"github.com/serversupervisor/server/internal/safego"
)

const (
	defaultPollIntervalSec = 10
	minPollIntervalSec     = 5
	maxPollIntervalSec     = 300

	maxHistoryHours   = 30 * 24
	historyPoints     = 300
	minBucketSec      = 60
	maxEventsPerPage  = 200
	eventRetention    = 400 * 24 * time.Hour
	eventCleanupEvery = 24 * time.Hour
)

// Repository is the data-access port of the service, satisfied by *database.DB.
type Repository interface {
	CreateUPSConnection(ctx context.Context, r models.UPSConnectionRequest) (string, error)
	UpdateUPSConnection(ctx context.Context, id string, r models.UPSConnectionRequest) error
	DeleteUPSConnection(ctx context.Context, id string) error
	ListUPSConnections(ctx context.Context) ([]models.UPSConnection, error)
	GetUPSConnection(ctx context.Context, id string) (*database.UPSConnectionFull, error)
	SetUPSConnectionResult(ctx context.Context, id, reason, detail string, at time.Time) error
	ListUPS(ctx context.Context) ([]database.UPSRecord, error)
	ListUPSByConnection(ctx context.Context, connectionID string) ([]database.UPSRecord, error)
	ListUPSByHost(ctx context.Context, hostID string) ([]database.UPSRecord, error)
	GetUPS(ctx context.Context, id string) (*database.UPSRecord, error)
	CreateUPS(ctx context.Context, connectionID, name, description string) (string, error)
	DeleteUPS(ctx context.Context, id string) error
	SaveUPS(ctx context.Context, u database.UPSRecord, events []models.UPSEvent, sample *models.UPSHistoryPoint) error
	ListUPSEvents(ctx context.Context, upsID string, beforeID int64, limit int) ([]models.UPSEvent, error)
	AddUPSEvent(ctx context.Context, upsID string, e models.UPSEvent) error
	DeleteUPSEventsBefore(ctx context.Context, before time.Time) error
	GetUPSHistory(ctx context.Context, upsID string, since time.Time, bucketSec int) ([]models.UPSHistoryPoint, error)
	SetUPSHosts(ctx context.Context, upsID string, hostIDs []string) error
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
	UpdateAuditLogStatus(ctx context.Context, id int64, status, details string) error
}

// Actor is who asks for a change, for the audit log.
type Actor struct{ Username, ClientIP string }

// Service holds the UPS use-cases and the poller.
type Service struct {
	repo    Repository
	bus     *events.Bus
	timeout time.Duration
	now     func() time.Time

	mu        sync.Mutex
	polls     map[string]*pollState
	cleanedAt time.Time
}

// pollState serializes the reads of one upsd server.
type pollState struct {
	mu   sync.Mutex
	last time.Time // guarded by Service.mu
}

func NewService(repo Repository, bus *events.Bus) *Service {
	return &Service{repo: repo, bus: bus, timeout: nutclient.DefaultTimeout, now: time.Now, polls: map[string]*pollState{}}
}

func (s *Service) audit(ctx context.Context, actor Actor, action, details string, err error) {
	status := "success"
	if err != nil {
		status = "failed"
	}
	if _, aerr := s.repo.CreateAuditLog(ctx, actor.Username, action, "", actor.ClientIP, details, status); aerr != nil {
		slog.ErrorContext(ctx, "ups: audit log not written", slog.String("action", action), slog.Any("err", aerr))
	}
}

// ── Connections ──────────────────────────────────────────────────────────────

func (s *Service) ListConnections(ctx context.Context) ([]models.UPSConnection, error) {
	return s.repo.ListUPSConnections(ctx)
}

func (s *Service) connection(ctx context.Context, id string) (*database.UPSConnectionFull, error) {
	if uuid.Validate(id) != nil {
		return nil, errConnectionNotFound()
	}
	c, err := s.repo.GetUPSConnection(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errConnectionNotFound()
	}
	return c, nil
}

func errConnectionNotFound() error {
	return apperr.NotFound("NUT connection not found").I18n(apperr.CodeUPSConnectionNotFound, nil)
}

func errUPSNotFound() error {
	return apperr.NotFound("UPS not found").I18n(apperr.CodeUPSNotFound, nil)
}

// normalize cleans a request and refuses what upsd could not use.
func normalize(r *models.UPSConnectionRequest) error {
	r.Name, r.Host, r.Username = strings.TrimSpace(r.Name), strings.TrimSpace(r.Host), strings.TrimSpace(r.Username)
	if len(r.Host) > 2 && r.Host[0] == '[' && r.Host[len(r.Host)-1] == ']' {
		r.Host = r.Host[1 : len(r.Host)-1] // [IPv6]
	}
	if r.Port == 0 {
		r.Port = nutclient.DefaultPort
	}
	if r.PollIntervalSec == 0 {
		r.PollIntervalSec = defaultPollIntervalSec
	}
	switch {
	case r.Name == "" || len(r.Name) > 255:
		return apperr.Validation("name is required (255 characters at most)").I18n(apperr.CodeUPSNameInvalid, nil)
	case r.Host == "" || len(r.Host) > 255 || !validHost(r.Host) || r.Port < 1 || r.Port > 65535:
		return apperr.Validation("address must be a host name or an IP, and port between 1 and 65535").I18n(apperr.CodeUPSAddressInvalid, nil)
	case r.PollIntervalSec < minPollIntervalSec || r.PollIntervalSec > maxPollIntervalSec:
		return apperr.Validation(fmt.Sprintf("poll interval must be between %d and %d seconds", minPollIntervalSec, maxPollIntervalSec)).
			I18n(apperr.CodeUPSIntervalInvalid, map[string]string{"min": strconv.Itoa(minPollIntervalSec), "max": strconv.Itoa(maxPollIntervalSec)})
	case len(r.Username) > 255 || len(r.Password) > 1024 || strings.ContainsFunc(r.Username+r.Password, unicode.IsControl):
		return apperr.Validation("NUT user or password contains characters upsd cannot read").I18n(apperr.CodeUPSCredentialsInvalid, nil)
	case r.Username == "" && r.Password != "":
		return apperr.Validation("a password needs a NUT user").I18n(apperr.CodeUPSUsernameRequired, nil)
	}
	return nil
}

func validHost(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	return !strings.ContainsFunc(h, func(r rune) bool {
		return r != '.' && r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func (s *Service) CreateConnection(ctx context.Context, actor Actor, r models.UPSConnectionRequest) (*models.UPSConnection, error) {
	if err := normalize(&r); err != nil {
		return nil, err
	}
	if r.Username != "" && r.Password == "" {
		return nil, apperr.Validation("the NUT user needs a password").I18n(apperr.CodeUPSPasswordRequired, nil)
	}
	id, err := s.repo.CreateUPSConnection(ctx, r)
	s.audit(ctx, actor, "ups_connection_create", describe(r), err)
	if err != nil {
		return nil, connectionDBError(err)
	}
	return s.publicConnection(ctx, id)
}

func (s *Service) UpdateConnection(ctx context.Context, actor Actor, id string, r models.UPSConnectionRequest) (*models.UPSConnection, error) {
	old, err := s.connection(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := normalize(&r); err != nil {
		return nil, err
	}
	// The stored password only goes to the server it was typed for.
	moved := r.Host != old.Host || r.Port != old.Port
	if r.Username != "" && r.Password == "" && (!old.HasPassword || moved) {
		return nil, apperr.Validation("type the NUT password again: the address changed or none is stored").I18n(apperr.CodeUPSPasswordRequired, nil)
	}
	err = s.repo.UpdateUPSConnection(ctx, id, r)
	s.audit(ctx, actor, "ups_connection_update", describe(r), err)
	if err != nil {
		return nil, connectionDBError(err)
	}
	s.bus.Publish(events.TopicUPS)
	return s.publicConnection(ctx, id)
}

func (s *Service) DeleteConnection(ctx context.Context, actor Actor, id string) error {
	c, err := s.connection(ctx, id)
	if err != nil {
		return err
	}
	err = s.repo.DeleteUPSConnection(ctx, id)
	s.audit(ctx, actor, "ups_connection_delete", fmt.Sprintf("%s (%s:%d)", c.Name, c.Host, c.Port), err)
	if err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.polls, id)
	s.mu.Unlock()
	s.bus.Publish(events.TopicUPS)
	return nil
}

func (s *Service) publicConnection(ctx context.Context, id string) (*models.UPSConnection, error) {
	c, err := s.connection(ctx, id)
	if err != nil {
		return nil, err
	}
	return &c.UPSConnection, nil
}

// describe says what an audited connection is; whether there is a password, not which.
func describe(r models.UPSConnectionRequest) string {
	return fmt.Sprintf("%s (%s:%d, user=%q, password_changed=%t, enabled=%t)", r.Name, r.Host, r.Port, r.Username, r.Password != "", r.Enabled)
}

func connectionDBError(err error) error {
	if database.IsUniqueViolation(err) {
		return apperr.Conflict("this upsd server is already configured").I18n(apperr.CodeUPSConnectionExists, nil)
	}
	return err
}

// TestConnection reads the list of UPS of a server that is not saved yet.
func (s *Service) TestConnection(ctx context.Context, r models.UPSConnectionRequest) (*models.UPSConnectionTest, error) {
	if strings.TrimSpace(r.Name) == "" {
		r.Name = "test"
	}
	if err := normalize(&r); err != nil {
		return nil, err
	}
	return s.test(ctx, nutclient.Config{Host: r.Host, Port: r.Port, Username: r.Username, Password: r.Password, Timeout: s.timeout}), nil
}

// TestConnectionByID does the same with a saved connection.
func (s *Service) TestConnectionByID(ctx context.Context, id string) (*models.UPSConnectionTest, error) {
	c, err := s.connection(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.test(ctx, s.config(c)), nil
}

func (s *Service) config(c *database.UPSConnectionFull) nutclient.Config {
	return nutclient.Config{Host: c.Host, Port: c.Port, Username: c.Username, Password: c.Password, Timeout: s.timeout}
}

func (s *Service) test(ctx context.Context, cfg nutclient.Config) *models.UPSConnectionTest {
	list, err := func() ([]nutclient.UPS, error) {
		client, err := nutclient.Dial(ctx, cfg)
		if err != nil {
			return nil, err
		}
		defer client.Close()
		return client.ListUPS()
	}()
	if err != nil {
		return &models.UPSConnectionTest{Reason: string(nutclient.ReasonOf(err)), Error: err.Error(), UPS: []models.UPSDetected{}}
	}
	out := &models.UPSConnectionTest{Success: true, UPS: make([]models.UPSDetected, 0, len(list))}
	for _, u := range list {
		out.UPS = append(out.UPS, models.UPSDetected{Name: u.Name, Description: u.Description})
	}
	return out
}

// ── UPS ──────────────────────────────────────────────────────────────────────

func (s *Service) List(ctx context.Context, scope hostscope.Scope) ([]models.UPS, error) {
	list, err := s.repo.ListUPS(ctx)
	if err != nil {
		return nil, err
	}
	return PresentAll(list, scope), nil
}

func (s *Service) ListByHost(ctx context.Context, hostID string, scope hostscope.Scope) ([]models.UPS, error) {
	list, err := s.repo.ListUPSByHost(ctx, hostID)
	if err != nil {
		return nil, err
	}
	return PresentAll(list, scope), nil
}

func (s *Service) record(ctx context.Context, id string) (*database.UPSRecord, error) {
	if uuid.Validate(id) != nil {
		return nil, errUPSNotFound()
	}
	u, err := s.repo.GetUPS(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errUPSNotFound()
	}
	return u, nil
}

func (s *Service) Get(ctx context.Context, id string, scope hostscope.Scope) (*models.UPSDetail, error) {
	u, err := s.record(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &models.UPSDetail{UPS: Present(*u, scope), Variables: make([]models.UPSVariable, 0, len(u.Variables))}
	for name, value := range u.Variables {
		out.Variables = append(out.Variables, models.UPSVariable{Name: name, Value: value})
	}
	slices.SortFunc(out.Variables, func(a, b models.UPSVariable) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Events returns a page of the history, newest first.
func (s *Service) Events(ctx context.Context, id string, beforeID int64, limit int) ([]models.UPSEvent, error) {
	if _, err := s.record(ctx, id); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > maxEventsPerPage {
		limit = 50
	}
	return s.repo.ListUPSEvents(ctx, id, max(beforeID, 0), limit)
}

// History returns the curves of the last hours.
func (s *Service) History(ctx context.Context, id string, hours int) (*models.UPSHistory, error) {
	u, err := s.record(ctx, id)
	if err != nil {
		return nil, err
	}
	conn, err := s.connection(ctx, u.ConnectionID)
	if err != nil {
		return nil, err
	}
	if hours <= 0 {
		hours = 24
	}
	hours = min(hours, maxHistoryHours)
	// A slice shorter than the poll interval would show holes that are not there.
	bucket := max(hours*3600/historyPoints, minBucketSec, 2*conn.PollIntervalSec)
	points, err := s.repo.GetUPSHistory(ctx, id, s.now().Add(-time.Duration(hours)*time.Hour), bucket)
	if err != nil {
		return nil, err
	}
	return &models.UPSHistory{BucketSec: bucket, Points: points}, nil
}

// SetHosts replaces the machines fed by a UPS.
func (s *Service) SetHosts(ctx context.Context, actor Actor, id string, hostIDs []string) error {
	u, err := s.record(ctx, id)
	if err != nil {
		return err
	}
	ids := slices.Clone(hostIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	err = s.repo.SetUPSHosts(ctx, id, ids)
	s.audit(ctx, actor, "ups_hosts_update", fmt.Sprintf("%s: %s", u.Name, strings.Join(ids, ", ")), err)
	if database.IsForeignKeyViolation(err) {
		return apperr.Validation("unknown host").I18n(apperr.CodeUPSUnknownHost, nil)
	}
	if err != nil {
		return err
	}
	s.bus.Publish(events.TopicUPS)
	return nil
}

// Delete forgets a UPS that upsd no longer declares. Any other would come back
// at the next poll without its history.
func (s *Service) Delete(ctx context.Context, actor Actor, id string) error {
	u, err := s.record(ctx, id)
	if err != nil {
		return err
	}
	if u.CommState != models.UPSCommMissing {
		return apperr.Conflict("upsd still declares this UPS").I18n(apperr.CodeUPSStillDeclared, nil)
	}
	err = s.repo.DeleteUPS(ctx, id)
	s.audit(ctx, actor, "ups_delete", u.Name, err)
	if err != nil {
		return err
	}
	s.bus.Publish(events.TopicUPS)
	return nil
}

// ── Polling ──────────────────────────────────────────────────────────────────

func (s *Service) pollStateOf(id string) *pollState {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.polls[id]
	if p == nil {
		p = &pollState{}
		s.polls[id] = p
	}
	return p
}

// PollDue reads every enabled server whose interval has elapsed. Each one is
// read on its own, so a server that hangs delays none of the others.
func (s *Service) PollDue(ctx context.Context) {
	conns, err := s.repo.ListUPSConnections(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "ups: cannot list the connections", slog.Any("err", err))
		return
	}
	now := s.now()
	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		p := s.pollStateOf(c.ID)
		s.mu.Lock()
		// Half a tick of tolerance, or a 10 s interval would be read every 15 s.
		due := now.Sub(p.last) >= time.Duration(c.PollIntervalSec)*time.Second-PollTick/2
		s.mu.Unlock()
		if due {
			go func() {
				defer safego.Recover(ctx, "ups.poll")
				s.poll(ctx, c.ID, false)
			}()
		}
	}
	s.cleanEvents(ctx, now)
}

// PollTick is how often PollDue looks for a server to read.
const PollTick = 5 * time.Second

func (s *Service) cleanEvents(ctx context.Context, now time.Time) {
	s.mu.Lock()
	due := now.Sub(s.cleanedAt) >= eventCleanupEvery
	if due {
		s.cleanedAt = now
	}
	s.mu.Unlock()
	if !due {
		return
	}
	if err := s.repo.DeleteUPSEventsBefore(ctx, now.Add(-eventRetention)); err != nil {
		slog.ErrorContext(ctx, "ups: event cleanup failed", slog.Any("err", err))
	}
}

// PollNow reads one server and waits for the result.
func (s *Service) PollNow(ctx context.Context, id string) (*models.UPSConnection, error) {
	if _, err := s.connection(ctx, id); err != nil {
		return nil, err
	}
	s.poll(ctx, id, true)
	return s.publicConnection(ctx, id)
}

// poll reads one server. When it is already being read, wait tells whether to
// read it again afterwards or to give up.
func (s *Service) poll(ctx context.Context, id string, wait bool) {
	p := s.pollStateOf(id)
	if wait {
		p.mu.Lock()
	} else if !p.mu.TryLock() {
		return
	}
	defer p.mu.Unlock()
	s.mu.Lock()
	p.last = s.now()
	s.mu.Unlock()

	fail := func(what string, err error) {
		slog.ErrorContext(ctx, "ups: "+what, slog.String("connection_id", logging.Sanitize(id)), slog.Any("err", err))
	}
	// Read again under the lock: the connection may have changed or gone.
	conn, err := s.repo.GetUPSConnection(ctx, id)
	if err != nil {
		fail("cannot read the connection", err)
		return
	}
	if conn == nil {
		return
	}
	known, err := s.repo.ListUPSByConnection(ctx, id)
	if err != nil {
		fail("cannot list the UPS", err)
		return
	}
	readErr := s.readServer(ctx, conn, known)
	if ctx.Err() != nil {
		return // the server stops: that says nothing about the UPS
	}
	reason, detail := "", ""
	if readErr != nil {
		reason, detail = string(nutclient.ReasonOf(readErr)), readErr.Error()
	}
	if reason != conn.LastErrorReason {
		slog.InfoContext(ctx, "ups: connection state changed", slog.String("connection", logging.Sanitize(conn.Name)), slog.String("reason", reason))
	}
	if err := s.repo.SetUPSConnectionResult(ctx, id, reason, detail, s.now()); err != nil {
		fail("cannot store the poll result", err)
	}
	s.bus.Publish(events.TopicUPS)
}

// readServer reads every UPS of a server and stores the results. It returns an
// error when the server itself could not be read to the end.
func (s *Service) readServer(ctx context.Context, conn *database.UPSConnectionFull, known []database.UPSRecord) error {
	byName := make(map[string]*database.UPSRecord, len(known))
	for i := range known {
		byName[known[i].Name] = &known[i]
	}
	// Whatever was not read when this returns is out of contact.
	loseRest := func(comm string) {
		for _, u := range byName {
			s.save(ctx, u, lose(u, comm, s.now()), nil)
		}
	}

	client, err := nutclient.Dial(ctx, s.config(conn))
	if err != nil {
		if ctx.Err() == nil {
			loseRest(models.UPSCommUnreachable)
		}
		return err
	}
	defer client.Close()
	listed, err := client.ListUPS()
	if err != nil {
		if ctx.Err() == nil {
			loseRest(models.UPSCommUnreachable)
		}
		return err
	}
	for _, l := range listed {
		u := byName[l.Name]
		if u == nil {
			newID, err := s.repo.CreateUPS(ctx, conn.ID, l.Name, l.Description)
			if err != nil {
				slog.ErrorContext(ctx, "ups: cannot add a UPS", slog.String("connection_id", conn.ID), slog.Any("err", err))
				continue
			}
			u = &database.UPSRecord{ID: newID, Name: l.Name}
			byName[l.Name] = u
		}
		u.Description = l.Description
		vars, err := client.ListVars(l.Name)
		if comm, about := commOf(err); about {
			s.save(ctx, u, lose(u, comm, s.now()), nil)
		} else if err != nil {
			if ctx.Err() == nil {
				loseRest(models.UPSCommUnreachable)
			}
			return err
		} else {
			now := s.now()
			evs := read(u, vars, now)
			on, _ := parseFlags(u.Status).onBattery()
			s.save(ctx, u, evs, &models.UPSHistoryPoint{Timestamp: now, UPSMetrics: metrics(vars), OnBattery: on})
		}
		delete(byName, l.Name)
	}
	loseRest(models.UPSCommMissing)
	return nil
}

func (s *Service) save(ctx context.Context, u *database.UPSRecord, evs []models.UPSEvent, sample *models.UPSHistoryPoint) {
	if err := s.repo.SaveUPS(ctx, *u, evs, sample); err != nil {
		slog.ErrorContext(ctx, "ups: cannot store a reading", slog.String("ups_id", u.ID), slog.Any("err", err))
		return
	}
	if len(evs) > 0 {
		s.bus.Publish(events.TopicUPSEvent)
	}
}

// commOf tells whether an error is about one UPS, the session being still
// usable for the others.
func commOf(err error) (comm string, about bool) {
	se, ok := asServerError(err)
	if !ok {
		return "", false
	}
	switch se.Code {
	case "DATA-STALE":
		return models.UPSCommStale, true
	case "DRIVER-NOT-CONNECTED":
		return models.UPSCommDriver, true
	default:
		return models.UPSCommRejected, true
	}
}
