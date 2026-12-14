package logs

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/logstore"
)

const (
	maxLimit      = 1000
	defaultLimit  = 200
	maxWindow     = 7 * 24 * time.Hour
	defaultWindow = time.Hour
)

// SearchParams is the structured filter the HTTP layer hands over. HostIDs
// nil means "every host" and is only legal for callers with unrestricted
// scope; an empty non-nil slice matches nothing.
type SearchParams struct {
	HostIDs     []string
	Text        string
	Unit        string
	MaxPriority *int // keep lines whose syslog priority <= this (0 emerg … 7 debug)
	Start, End  time.Time
	Limit       int
	Raw         string // admin-only LogsQL fragment, always ANDed with the host filter
}

// BuildQuery turns params into LogsQL. The host filter is built first and
// every user value is a quoted literal, so no input can widen the host scope.
func BuildQuery(p SearchParams) (string, error) {
	parts := []string{}
	if p.HostIDs != nil {
		if len(p.HostIDs) == 0 {
			return "", apperr.Validation("no accessible host")
		}
		parts = append(parts, logstore.InHosts(p.HostIDs))
	}
	if p.Unit != "" {
		parts = append(parts, "unit:="+logstore.Quote(p.Unit))
	}
	if p.MaxPriority != nil {
		if *p.MaxPriority < 0 || *p.MaxPriority > 7 {
			return "", apperr.Validation("priority must be between 0 and 7")
		}
		parts = append(parts, fmt.Sprintf("priority:range[0, %d]", *p.MaxPriority))
	}
	if t := strings.TrimSpace(p.Text); t != "" {
		parts = append(parts, logstore.Quote(t))
	}
	if r := strings.TrimSpace(p.Raw); r != "" {
		parts = append(parts, "("+r+")")
	}
	if len(parts) == 0 {
		return "*", nil
	}
	return strings.Join(parts, " AND "), nil
}

func normalizeWindow(p *SearchParams, now time.Time) error {
	if p.End.IsZero() {
		p.End = now
	}
	if p.Start.IsZero() {
		p.Start = p.End.Add(-defaultWindow)
	}
	if !p.Start.Before(p.End) {
		return apperr.Validation("start must be before end")
	}
	if p.Raw == "" && p.End.Sub(p.Start) > maxWindow {
		return apperr.Validation("time window is limited to 7 days")
	}
	return nil
}

// Search returns matching lines, newest first.
func (s *Service) Search(ctx context.Context, p SearchParams) ([]logstore.Entry, error) {
	if err := normalizeWindow(&p, time.Now()); err != nil {
		return nil, err
	}
	if p.Limit <= 0 {
		p.Limit = defaultLimit
	}
	if p.Limit > maxLimit {
		p.Limit = maxLimit
	}
	q, err := BuildQuery(p)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	entries, err := s.store.Query(ctx, q, p.Start, p.End, p.Limit)
	if err != nil {
		return nil, storeErr(err)
	}
	return entries, nil
}

// Hits returns a histogram for the same filter.
func (s *Service) Hits(ctx context.Context, p SearchParams, step time.Duration) ([]logstore.Bucket, error) {
	if err := normalizeWindow(&p, time.Now()); err != nil {
		return nil, err
	}
	if step < time.Minute {
		step = time.Minute
	}
	if n := p.End.Sub(p.Start) / step; n > 500 {
		step = p.End.Sub(p.Start) / 500
	}
	q, err := BuildQuery(p)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, err := s.store.Hits(ctx, q, p.Start, p.End, step)
	if err != nil {
		return nil, storeErr(err)
	}
	return b, nil
}

func storeErr(err error) error {
	return apperr.BadGateway("log store unavailable").I18n(apperr.CodeLogsUnavailable, nil)
}
