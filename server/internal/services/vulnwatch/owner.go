package vulnwatch

// The owner's writes, made from the web interface only: no MCP tool reaches
// them, and a pass never changes what they store.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// Accept records that the owner accepts the risk of a vulnerability, replacing
// an earlier decision.
func (s *Service) Accept(ctx context.Context, by Actor, id int64, in models.VulnDecisionUpdate) (*models.Vulnerability, error) {
	now := s.now().UTC().Truncate(time.Microsecond)
	d, err := decision(in, now)
	if err != nil {
		return nil, apperr.Validation(err.Error()).I18n(apperr.CodeVulnWatchDecisionInvalid, nil)
	}
	d.AcceptedAt, d.AcceptedBy = now, by.Username

	return s.change(ctx, id, func(tx *database.VulnTx, v *database.VulnItem) error {
		if closed(v.Status) {
			return apperr.Conflict("the line is already closed").I18n(apperr.CodeVulnWatchItemClosed, nil)
		}
		// The owner decides on what was shown.
		if v.Priority != d.Priority {
			return apperr.Conflict("the priority changed since it was read").I18n(apperr.CodeVulnWatchPriorityChanged, nil)
		}
		if p := v.Decision; p != nil && p.Reason == d.Reason && p.Priority == d.Priority && deref(p.ReviewOn) == deref(d.ReviewOn) {
			return nil
		}
		if err := tx.SetDecision(ctx, v.ID, d, now); err != nil {
			return err
		}
		return audit(ctx, tx, by, "vulnwatch_decision_set", fmt.Sprintf("item=%d product=%q priority=%q reason=%q review_on=%q",
			v.ID, short(v.Product), d.Priority, short(d.Reason), deref(d.ReviewOn)))
	})
}

// decision checks what the owner sent.
func decision(in models.VulnDecisionUpdate, now time.Time) (*models.VulnDecision, error) {
	if err := cleanLine("reason", &in.Reason, maxRiskReason); err != nil {
		return nil, err
	}
	if in.Reason == "" {
		return nil, invalid("reason is required")
	}
	if !slices.Contains(priorities, in.Priority) {
		return nil, invalid("priority must be one of %s", strings.Join(priorities, ", "))
	}
	d := &models.VulnDecision{Reason: in.Reason, Priority: in.Priority}
	if deref(in.ReviewOn) != "" {
		day, err := time.Parse(time.DateOnly, *in.ReviewOn)
		today := now.Truncate(24 * time.Hour)
		if err != nil || day.Before(today) || day.After(today.AddDate(maxReviewYears, 0, 0)) {
			return nil, invalid("review_on must be a date from today to %d years ahead", maxReviewYears)
		}
		d.ReviewOn = in.ReviewOn
	}
	return d, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Unaccept removes the decision of a vulnerability.
func (s *Service) Unaccept(ctx context.Context, by Actor, id int64) (*models.Vulnerability, error) {
	return s.change(ctx, id, func(tx *database.VulnTx, v *database.VulnItem) error {
		if v.Decision == nil {
			return nil
		}
		if err := tx.SetDecision(ctx, v.ID, nil, s.now().UTC()); err != nil {
			return err
		}
		return audit(ctx, tx, by, "vulnwatch_decision_remove", fmt.Sprintf("item=%d product=%q", v.ID, short(v.Product)))
	})
}

// SetComment replaces the owner's comment; empty removes it.
func (s *Service) SetComment(ctx context.Context, by Actor, id int64, in models.VulnCommentUpdate) (*models.Vulnerability, error) {
	comment := strings.TrimSpace(cleanBlock(in.Comment))
	if err := checkText("comment", comment, maxComment, "\n"); err != nil {
		return nil, apperr.Validation(err.Error()).I18n(apperr.CodeVulnWatchCommentInvalid, nil)
	}
	return s.change(ctx, id, func(tx *database.VulnTx, v *database.VulnItem) error {
		if v.OwnerComment == comment {
			return nil
		}
		if err := tx.SetComment(ctx, v.ID, comment, s.now().UTC()); err != nil {
			return err
		}
		// Like the context, its text stays out of the audit log.
		return audit(ctx, tx, by, "vulnwatch_comment_update", fmt.Sprintf("item=%d product=%q length=%d->%d",
			v.ID, short(v.Product), utf8.RuneCountInString(v.OwnerComment), utf8.RuneCountInString(comment)))
	})
}

// Delete removes a line recorded by mistake.
func (s *Service) Delete(ctx context.Context, by Actor, id int64) error {
	return s.repo.InVulnTx(ctx, func(tx *database.VulnTx) error {
		v, err := item(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := tx.DeleteItem(ctx, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "vulnwatch_item_delete", fmt.Sprintf("item=%d product=%q identifiers=%q",
			id, short(v.Product), short(strings.Join(v.Identifiers, " "))))
	})
}

func item(ctx context.Context, tx *database.VulnTx, id int64) (*database.VulnItem, error) {
	v, err := tx.Item(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("no vulnerability with this id").I18n(apperr.CodeVulnWatchItemNotFound, nil)
	}
	return v, err
}

// change runs one write on a line and returns it as it then is.
func (s *Service) change(ctx context.Context, id int64, write func(*database.VulnTx, *database.VulnItem) error) (*models.Vulnerability, error) {
	var out models.Vulnerability
	err := s.repo.InVulnTx(ctx, func(tx *database.VulnTx) error {
		v, err := item(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := write(tx, v); err != nil {
			return err
		}
		if v, err = item(ctx, tx, id); err != nil {
			return err
		}
		out = present(*v, s.now())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}
