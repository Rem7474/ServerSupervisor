package pullrequests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/vulnwatch"
)

// What an MCP client reads and writes. Every method here is limited to the
// repositories visible by Claude: a hidden one is in no answer, error or count,
// and its pull requests answer like unknown ones.

const (
	maxCheckReason = 500
	// lateExamination is how long a pull request can wait before the owner is
	// told.
	lateExamination = 48 * time.Hour
	// oldRead is well past the slowest reading schedule, hourly.
	oldRead = 3 * time.Hour
)

// Results of recording an examination.
const (
	CheckRecorded  = "recorded"
	CheckUnchanged = "unchanged"
)

// ClaudePull is a pull request with its text.
type ClaudePull struct {
	PullRequest   models.GitPullRequest
	Body          string
	BodyTruncated bool
}

// CheckInput is one examination.
type CheckInput struct {
	PullRequestID int64
	HeadSHA       string
	Result        string
	Reason        string
}

// ClaudePulls returns the open pull requests.
func (s *Service) ClaudePulls(ctx context.Context) ([]models.GitPullRequest, error) {
	rows, err := s.repo.ListGitPulls(ctx, 0, true)
	if err != nil {
		return nil, err
	}
	out := make([]models.GitPullRequest, len(rows))
	for i, row := range rows {
		out[i] = row.GitPullRequest
		out[i].HTMLURL = models.GitPullURL(row.Repository, row.Number)
	}
	return out, nil
}

func unknownPull() error {
	return apperr.NotFound("no pull request with that id: use one given by list_pull_requests")
}

// ClaudePull returns one pull request, open or not.
func (s *Service) ClaudePull(ctx context.Context, id int64) (*ClaudePull, error) {
	if id <= 0 {
		return nil, unknownPull()
	}
	rows, err := s.repo.ListGitPulls(ctx, id, true)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, unknownPull()
	}
	out := &ClaudePull{PullRequest: rows[0].GitPullRequest, Body: rows[0].Body, BodyTruncated: rows[0].BodyTruncated}
	out.PullRequest.HTMLURL = models.GitPullURL(rows[0].Repository, rows[0].Number)
	return out, nil
}

// ClaudeRepositories returns the followed repositories.
func (s *Service) ClaudeRepositories(ctx context.Context) ([]models.GitRepository, error) {
	repos, err := s.repo.ListGitRepositories(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(repos, func(r models.GitRepository) bool { return !r.ClaudeVisible }), nil
}

// Outdated tells that a repository was not read lately: what it shows may miss
// pull requests.
func (s *Service) Outdated(r models.GitRepository) bool {
	return r.LastErrorReason != "" || r.LastReadAt == nil || s.now().Sub(*r.LastReadAt) > oldRead
}

// ClaudeAlerts returns the open alerts by repository name.
func (s *Service) ClaudeAlerts(ctx context.Context) (map[string][]models.GitDependencyAlert, error) {
	out, err := s.repo.ListGitClaudeAlerts(ctx)
	if err != nil {
		return nil, err
	}
	for repository, alerts := range out {
		for i := range alerts {
			alerts[i].HTMLURL = alertURL(repository, alerts[i].Number)
		}
	}
	return out, nil
}

func alertURL(repository string, number int) string {
	return fmt.Sprintf("%s/%s/security/dependabot/%d", githubWeb, repository, number)
}

// RecordCheck stores the examination of a commit of an open pull request, with
// its audit entry. Writing the same one again changes nothing.
func (s *Service) RecordCheck(ctx context.Context, by Actor, in CheckInput) (string, *models.GitPullCheck, error) {
	in.HeadSHA = strings.TrimSpace(in.HeadSHA)
	in.Reason = strings.TrimSpace(strings.ReplaceAll(in.Reason, "\r\n", "\n"))
	if !slices.Contains(models.GitCheckResults, in.Result) {
		return "", nil, apperr.Validation("result must be one of " + strings.Join(models.GitCheckResults, ", "))
	}
	if in.HeadSHA == "" {
		return "", nil, apperr.Validation("head_sha is required: the commit that was examined")
	}
	if in.Reason == "" {
		return "", nil, apperr.Validation("reason is required")
	}
	if err := vulnwatch.CheckText("reason", in.Reason, maxCheckReason, "\n"); err != nil {
		return "", nil, err
	}

	result := CheckRecorded
	check := models.GitPullCheck{HeadSHA: in.HeadSHA, Result: in.Result, Reason: in.Reason,
		CheckedAt: s.now().UTC().Truncate(time.Microsecond), CheckedBy: by.Username}
	err := s.repo.InGitCheckTx(ctx, func(tx *database.GitCheckTx) error {
		target, err := tx.Target(ctx, in.PullRequestID)
		if errors.Is(err, sql.ErrNoRows) {
			return unknownPull()
		}
		if err != nil {
			return err
		}
		if target.State != "open" {
			return apperr.Conflict("the pull request is no longer open: nothing to record")
		}
		if target.HeadSHA != in.HeadSHA {
			return apperr.Conflict("the pull request changed since it was read: read it again with get_pull_request and examine its current commit")
		}
		prev, err := tx.Check(ctx, in.PullRequestID)
		if err != nil {
			return err
		}
		if prev != nil && prev.HeadSHA == check.HeadSHA && prev.Result == check.Result && prev.Reason == check.Reason {
			result, check = CheckUnchanged, *prev
			return nil
		}
		if err := tx.SaveCheck(ctx, in.PullRequestID, check); err != nil {
			return err
		}
		details := fmt.Sprintf("pull_request=%d repository=%q number=%d head=%q result=%s reason=%q",
			in.PullRequestID, target.Repository, target.Number, bounded(check.HeadSHA, 12), check.Result, bounded(check.Reason, 80))
		if by.Client != "" {
			details += fmt.Sprintf(" via=%q grant=%s", bounded(by.Client, 80), by.GrantID)
		}
		return tx.Audit(ctx, by.Username, "vulnwatch_pr_check", by.ClientIP, details)
	})
	if err != nil {
		return "", nil, err
	}
	return result, &check, nil
}
