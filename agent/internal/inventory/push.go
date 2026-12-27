package inventory

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	docker "github.com/fsouza/go-dockerclient"

	"github.com/serversupervisor/agent/internal/config"
)

const (
	interval     = 6 * time.Hour
	jitter       = 30 * time.Minute
	startDelay   = 5 * time.Minute
	readyTimeout = 15 * time.Minute
	blockedDelay = time.Hour

	tokenPrefix = "ssi_"
)

var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}

// timeoutDelays space the new readings after one that ran out of time, then the
// normal cycle resumes.
var timeoutDelays = []time.Duration{5 * time.Minute, 15 * time.Minute}

var (
	errRefused = errors.New("inventory token refused")
	// errBlocked: an administrator revoked the access. Asking again is
	// pointless until they allow it, so the agent only checks now and then.
	errBlocked = errors.New("inventory access revoked on the server")
	errTooOld  = errors.New("the server does not receive inventories yet")
)

// Pusher sends the inventory, under a token that opens nothing else.
type Pusher struct {
	cfg     *config.Config
	client  *http.Client
	collect func(context.Context) Report
	after   func(time.Duration) <-chan time.Time
	ready   <-chan struct{}
	token   string
	// timedOut: the last reading had a section that ran out of time.
	timedOut bool
}

// NewPusher builds a pusher; dockerClient is the agent's shared client.
func NewPusher(cfg *config.Config, version string, dockerClient func() (*docker.Client, error)) *Pusher {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.InsecureSkipVerify} //nolint:gosec // operator's choice
	return &Pusher{
		cfg: cfg,
		client: &http.Client{
			Transport: tr, Timeout: 60 * time.Second,
			// A redirect would carry the inventory or the agent key elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		collect: func(ctx context.Context) Report { return Collect(ctx, cfg, version, dockerClient) },
		after:   time.After,
	}
}

// WaitFor holds the first push until ready is closed, for at most fifteen
// minutes: the package lists are then fresh and the disk is left to one reader.
func (p *Pusher) WaitFor(ready <-chan struct{}) { p.ready = ready }

// Run pushes shortly after the start, then every six hours, until ctx ends.
// The random offsets keep a fleet from reporting all at once. A reading that
// ran out of time is sent as it is and taken again after a few minutes.
func (p *Pusher) Run(ctx context.Context) {
	wait := rand.N(startDelay)
	if p.ready != nil {
		select {
		case <-ctx.Done():
			return
		case <-p.ready:
		case <-p.after(readyTimeout):
		}
		wait = 0
	}
	for failures, retries := 0, 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-p.after(wait):
		}
		err := p.Push(ctx)
		switch {
		case err == nil:
			failures = 0
			if p.timedOut && retries < len(timeoutDelays) {
				wait = timeoutDelays[retries]
				retries++
			} else {
				retries, wait = 0, interval-jitter/2+rand.N(jitter)
			}
			slog.Debug("inventory sent")
			continue
		case errors.Is(err, errBlocked):
			wait = blockedDelay
		case errors.Is(err, errTooOld):
			wait = interval
		default:
			wait = retryDelays[min(failures, len(retryDelays)-1)]
			failures++
		}
		if ctx.Err() == nil {
			slog.Warn("inventory not sent", "err", err, "retry_in", wait)
		}
	}
}

// Push reads the inventory and sends it once, fetching a token when needed.
func (p *Pusher) Push(ctx context.Context) error {
	if p.token == "" {
		p.token = p.savedToken()
	}
	if p.token == "" {
		if err := p.enroll(ctx); err != nil {
			return err
		}
	}
	report := p.collect(ctx)
	p.timedOut = report.timedOut
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	err = p.send(ctx, body)
	if !errors.Is(err, errRefused) {
		return err
	}
	if p.cfg.InventoryToken != "" { // set by hand: nothing to exchange
		return errBlocked
	}
	if err := p.enroll(ctx); err != nil {
		return err
	}
	return p.send(ctx, body)
}

func (p *Pusher) send(ctx context.Context, body []byte) error {
	status, _, err := p.post(ctx, "/api/agent/inventory", "Authorization", "Bearer "+p.token, body)
	switch {
	case err != nil:
		return err
	case status == http.StatusNoContent:
		return nil
	case status == http.StatusUnauthorized:
		return errRefused
	case status == http.StatusNotFound:
		return errTooOld
	}
	return fmt.Errorf("server returned status %d", status)
}

// enroll trades the agent key for a token limited to this machine's inventory.
func (p *Pusher) enroll(ctx context.Context) error {
	status, body, err := p.post(ctx, "/api/agent/inventory/token", "X-API-Key", p.cfg.APIKey, nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusForbidden:
		return errBlocked
	case status == http.StatusNotFound:
		return errTooOld
	case status != http.StatusCreated:
		return fmt.Errorf("no inventory token: server returned status %d", status)
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &created); err != nil || !strings.HasPrefix(created.Token, tokenPrefix) {
		return errors.New("no inventory token: the server's answer was not understood")
	}
	p.token = created.Token
	if err := saveToken(p.cfg.InventoryTokenFile, p.token); err != nil {
		// Still usable: the next start fetches another one.
		slog.Warn("inventory token not saved", "path", p.cfg.InventoryTokenFile, "err", err)
	}
	return nil
}

func (p *Pusher) post(ctx context.Context, path, header, value string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.cfg.ServerURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header, value)
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, answer, err
}

func (p *Pusher) savedToken() string {
	if p.cfg.InventoryToken != "" {
		return p.cfg.InventoryToken
	}
	b, err := os.ReadFile(p.cfg.InventoryTokenFile)
	if t := strings.TrimSpace(string(b)); err == nil && strings.HasPrefix(t, tokenPrefix) {
		return t
	}
	return ""
}

// saveToken writes the token for the agent's user only, replacing the file in
// one step.
func saveToken(path, token string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".inventory-token-*") // 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(token + "\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
