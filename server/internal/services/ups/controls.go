package ups

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/logging"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/nutclient"
)

// open returns a UPS and a session with its server.
func (s *Service) open(ctx context.Context, id string) (*database.UPSRecord, *database.UPSConnectionFull, *nutclient.Client, error) {
	u, err := s.record(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	conn, err := s.connection(ctx, u.ConnectionID)
	if err != nil {
		return u, nil, nil, err
	}
	if !conn.Enabled {
		return u, conn, nil, apperr.Conflict("the NUT connection is disabled").I18n(apperr.CodeUPSConnectionDisabled, nil)
	}
	client, err := nutclient.Dial(ctx, s.config(conn))
	if err != nil {
		return u, conn, nil, nutError(err)
	}
	return u, conn, client, nil
}

// nutError turns a failure into what the administrator can act on. None of
// these is a 401 or a 403: the session with ServerSupervisor is not at stake.
func nutError(err error) error {
	var uncertain *nutclient.UncertainError
	if errors.As(err, &uncertain) {
		return apperr.BadGateway("no answer after the request was sent: it may have been carried out").I18n(apperr.CodeUPSOutcomeUnknown, nil)
	}
	switch nutclient.ReasonOf(err) {
	case nutclient.ReasonNoCredentials:
		return apperr.Conflict("the connection has no NUT user").I18n(apperr.CodeUPSNoCredentials, nil)
	case nutclient.ReasonAccessDenied:
		return apperr.BadGateway("upsd refused the user, the password or the right").I18n(apperr.CodeUPSAccessDenied, nil)
	case nutclient.ReasonRejected:
		code := ""
		if se, ok := asServerError(err); ok {
			code = se.Code
		}
		return apperr.BadGateway("upsd refused the request: "+code).I18n(apperr.CodeUPSRejected, map[string]string{"reason": code})
	default:
		return apperr.BadGateway("upsd cannot be reached").I18n(apperr.CodeUPSUnreachable, nil)
	}
}

// Controls reads from upsd what can be asked of a UPS right now.
func (s *Service) Controls(ctx context.Context, id string) (*models.UPSControls, error) {
	u, conn, client, err := s.open(ctx, id)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	out := &models.UPSControls{
		CanWrite: conn.Username != "" && conn.HasPassword, Commands: []models.UPSCommand{}, Variables: []models.UPSWritable{}, Blocked: []string{},
	}
	commands, err := client.ListCommands(u.Name)
	if err != nil {
		return nil, nutError(err)
	}
	slices.Sort(commands)
	for _, c := range commands {
		if risk, ok := commandRisk(c, parseFlags(u.Status)); ok {
			out.Commands = append(out.Commands, models.UPSCommand{Name: c, Risk: risk})
		} else {
			out.Blocked = append(out.Blocked, c)
		}
	}
	writable, err := client.ListWritable(u.Name)
	if err != nil {
		return nil, nutError(err)
	}
	names := make([]string, 0, len(writable))
	for name := range writable {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if variableBlocked(name) {
			out.Blocked = append(out.Blocked, name)
			continue
		}
		v, err := describeVariable(client, u.Name, name, writable[name])
		if err != nil {
			return nil, nutError(err)
		}
		if v.Description, err = client.VarDescription(u.Name, name); err != nil {
			if _, refused := asServerError(err); !refused {
				return nil, nutError(err)
			}
		}
		out.Variables = append(out.Variables, v)
	}
	return out, nil
}

func describeVariable(client *nutclient.Client, ups, name, value string) (models.UPSWritable, error) {
	v := models.UPSWritable{Name: name, Value: value, Risk: variableRisk(name), Options: []string{}, Ranges: []models.UPSRange{}}
	t, err := client.Type(ups, name)
	if err != nil {
		return v, err
	}
	v.Kind, v.MaxLength = valueKind(t), t.MaxLen
	if t.Enum {
		options, err := client.ListEnum(ups, name)
		if err != nil {
			return v, err
		}
		v.Options = append(v.Options, options...)
	}
	if t.Range {
		ranges, err := client.ListRange(ups, name)
		if err != nil {
			return v, err
		}
		for _, r := range ranges {
			v.Ranges = append(v.Ranges, models.UPSRange{Min: r.Min, Max: r.Max})
		}
	}
	return v, nil
}

// audited runs a change between two writes of its audit row. The row comes
// first: a change that cannot be traced is not made.
func (s *Service) audited(ctx context.Context, actor Actor, action, details string, run func() error) error {
	row, err := s.repo.CreateAuditLog(ctx, actor.Username, action, "", actor.ClientIP, details, "pending")
	if err != nil {
		return err
	}
	err = run()
	status := "success"
	if err != nil {
		// Two words the interface knows; the message says when nobody knows.
		status, details = "failed", details+" — "+apperr.From(err).Message
	}
	// The caller may have left; what was done must still be written.
	if uerr := s.repo.UpdateAuditLogStatus(context.WithoutCancel(ctx), row, status, details); uerr != nil {
		slog.ErrorContext(ctx, "ups: audit log not updated", slog.String("action", action), slog.Any("err", uerr))
	}
	return err
}

// recordAction adds an accepted request to the history of the UPS.
func (s *Service) recordAction(ctx context.Context, upsID, kind, detail string, actor Actor) {
	e := models.UPSEvent{Type: kind, OccurredAt: s.now(), Username: actor.Username, Detail: detail}
	if err := s.repo.AddUPSEvent(context.WithoutCancel(ctx), upsID, e); err != nil {
		slog.ErrorContext(ctx, "ups: event not stored", slog.String("ups_id", logging.Sanitize(upsID)), slog.Any("err", err))
		return
	}
	s.bus.Publish(events.TopicUPS)
}

// short keeps what a caller typed from filling the audit log.
func short(text string) string {
	if r := []rune(text); len(r) > maxValueBytes {
		return string(r[:maxValueBytes]) + "…"
	}
	return text
}

func errRiskNotAcknowledged() error {
	return apperr.Validation("this change can cut the power of the machines: acknowledge the risk").I18n(apperr.CodeUPSRiskNotAcknowledged, nil)
}

// RunCommand asks upsd to run an instant command. Success means that upsd
// passed it on, not that the UPS did it. It is sent once, whatever happens.
func (s *Service) RunCommand(ctx context.Context, actor Actor, id string, r models.UPSCommandRequest) error {
	u, err := s.record(ctx, id)
	if err != nil {
		return err
	}
	return s.audited(ctx, actor, "ups_command", fmt.Sprintf("%s: %q", u.Name, short(r.Command)), func() error {
		if _, ok := allowedCommands[r.Command]; !ok {
			return apperr.Validation("ServerSupervisor never sends this command").I18n(apperr.CodeUPSCommandBlocked, nil)
		}
		_, _, client, err := s.open(ctx, id)
		if err != nil {
			return err
		}
		defer client.Close()
		vars, err := client.ListVars(u.Name)
		if err != nil {
			return nutError(err)
		}
		status := parseFlags(vars["ups.status"])
		if risk, _ := commandRisk(r.Command, status); risk != models.UPSRiskLow && !r.AcknowledgeRisk {
			return errRiskNotAcknowledged()
		}
		if on, known := status.onBattery(); startsBatteryTest(r.Command) && (on || !known || status.has("LB")) {
			return apperr.Conflict("a battery test needs mains power and a charged battery").I18n(apperr.CodeUPSTestNotNow, nil)
		}
		supported, err := client.ListCommands(u.Name)
		if err != nil {
			return nutError(err)
		}
		if !slices.Contains(supported, r.Command) {
			return apperr.Validation("this UPS does not support the command").I18n(apperr.CodeUPSCommandUnsupported, nil)
		}
		if err := client.InstantCommand(u.Name, r.Command); err != nil {
			return nutError(err)
		}
		s.recordAction(ctx, id, "command", r.Command, actor)
		return nil
	})
}

// SetVariable asks upsd to change a writable variable, with the same meaning of
// success as RunCommand. What upsd accepts is read again, not taken from the caller.
func (s *Service) SetVariable(ctx context.Context, actor Actor, id string, r models.UPSVariableRequest) error {
	u, err := s.record(ctx, id)
	if err != nil {
		return err
	}
	return s.audited(ctx, actor, "ups_variable_set", fmt.Sprintf("%s: %q = %q", u.Name, short(r.Name), short(r.Value)), func() error {
		if variableBlocked(r.Name) {
			return apperr.Validation("ServerSupervisor never changes this variable").I18n(apperr.CodeUPSVariableBlocked, nil)
		}
		_, _, client, err := s.open(ctx, id)
		if err != nil {
			return err
		}
		defer client.Close()
		writable, err := client.ListWritable(u.Name)
		if err != nil {
			return nutError(err)
		}
		old, ok := writable[r.Name]
		if !ok {
			return apperr.Validation("this UPS does not let the variable be changed").I18n(apperr.CodeUPSVariableUnsupported, nil)
		}
		v, err := describeVariable(client, u.Name, r.Name, old)
		if err != nil {
			return nutError(err)
		}
		if err := checkValue(v, r.Value); err != nil {
			return apperr.Validation("the UPS does not accept this value").I18n(apperr.CodeUPSValueInvalid, nil)
		}
		if v.Risk != models.UPSRiskLow && !r.AcknowledgeRisk {
			return errRiskNotAcknowledged()
		}
		if err := client.SetVar(u.Name, r.Name, r.Value); err != nil {
			return nutError(err)
		}
		s.recordAction(ctx, id, "variable_set", strings.TrimSpace(fmt.Sprintf("%s: %s → %s", r.Name, old, r.Value)), actor)
		return nil
	})
}
