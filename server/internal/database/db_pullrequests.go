package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

// GitAccountFull is a connection with its credentials. Reserved for the code
// that talks to GitHub, never returned to API clients.
type GitAccountFull struct {
	ID              string
	Name            string
	Kind            string
	AppID           int64
	AppSlug         string
	PrivateKey      string `json:"-"`
	InstallationID  int64
	Token           string `json:"-"`
	LastErrorReason string
	LastErrorAt     *time.Time
	LastSuccessAt   *time.Time
}

// GitPullRow is a pull request to store.
type GitPullRow struct {
	models.GitPullRequest
	Body          string
	BodyTruncated bool
}

// GitStoredPull is what is already known of an open pull request.
type GitStoredPull struct {
	HeadSHA string
	Updates []models.GitDependencyUpdate
}

// GitClosedPull is a pull request that is no longer open.
type GitClosedPull struct {
	Number   int
	State    string // closed or merged
	ClosedAt time.Time
}

const gitAccountColumns = `id, name, kind, app_id, app_slug, private_key, installation_id, token,
	last_error_reason, last_error_at, last_success_at`

func scanGitAccount(row interface{ Scan(...any) error }) (GitAccountFull, error) {
	var a GitAccountFull
	err := row.Scan(&a.ID, &a.Name, &a.Kind, &a.AppID, &a.AppSlug, &a.PrivateKey, &a.InstallationID, &a.Token,
		&a.LastErrorReason, &a.LastErrorAt, &a.LastSuccessAt)
	return a, err
}

// CreateGitAccount inserts a connection and returns its id.
func (db *DB) CreateGitAccount(ctx context.Context, a GitAccountFull) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO git_accounts (name, kind, app_id, app_slug, private_key, token)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		a.Name, a.Kind, a.AppID, a.AppSlug, a.PrivateKey, a.Token).Scan(&id)
	return id, err
}

// ListGitAccounts returns every connection with its credentials.
func (db *DB) ListGitAccounts(ctx context.Context) ([]GitAccountFull, error) {
	rows, err := db.conn.QueryContext(ctx, `SELECT `+gitAccountColumns+` FROM git_accounts ORDER BY lower(name), created_at`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []GitAccountFull{}
	for rows.Next() {
		a, err := scanGitAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// HasGitConnections reports whether an account or a repository is registered.
func (db *DB) HasGitConnections(ctx context.Context) (bool, error) {
	var has bool
	err := db.conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM git_accounts) OR EXISTS (SELECT 1 FROM git_repositories)`).Scan(&has)
	return has, err
}

// GetGitAccount returns nil when there is no such connection.
func (db *DB) GetGitAccount(ctx context.Context, id string) (*GitAccountFull, error) {
	a, err := scanGitAccount(db.conn.QueryRowContext(ctx, `SELECT `+gitAccountColumns+` FROM git_accounts WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// SetGitInstallation records where a GitHub App is installed, 0 once removed.
func (db *DB) SetGitInstallation(ctx context.Context, id string, installationID int64) error {
	_, err := db.conn.ExecContext(ctx, `UPDATE git_accounts SET installation_id = $2 WHERE id = $1`, id, installationID)
	return err
}

// SetGitAccountToken replaces a token and forgets the error of the old one.
func (db *DB) SetGitAccountToken(ctx context.Context, id, token string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE git_accounts SET token = $2, last_error_reason = '', last_error_at = NULL WHERE id = $1`, id, token)
	return err
}

// SetGitAccountResult records the last exchange with GitHub; an empty reason is
// a success.
func (db *DB) SetGitAccountResult(ctx context.Context, id, reason string, at time.Time) error {
	_, err := db.conn.ExecContext(ctx, `
		UPDATE git_accounts SET last_error_reason = $2::text,
			last_error_at = CASE WHEN $2::text = '' THEN NULL ELSE $3::timestamptz END,
			last_success_at = CASE WHEN $2::text = '' THEN $3::timestamptz ELSE last_success_at END
		WHERE id = $1`, id, reason, at)
	return err
}

// DeleteGitAccount removes a connection and its repositories.
func (db *DB) DeleteGitAccount(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM git_accounts WHERE id = $1`, id)
	return err
}

// ListGitRepositories returns the tracked repositories.
func (db *DB) ListGitRepositories(ctx context.Context) ([]models.GitRepository, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, account_id, owner || '/' || name, private, claude_visible, alerts_state,
		       last_read_at, last_error_reason, last_error_at
		FROM git_repositories ORDER BY lower(owner), lower(name)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.GitRepository{}
	for rows.Next() {
		var r models.GitRepository
		if err := rows.Scan(&r.ID, &r.AccountID, &r.FullName, &r.Private, &r.ClaudeVisible, &r.AlertsState,
			&r.LastReadAt, &r.LastErrorReason, &r.LastErrorAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// TrackGitRepository adds a repository or changes what is ticked for it. An
// existing one moves to the given account.
func (db *DB) TrackGitRepository(ctx context.Context, accountID *string, owner, name string, private, claudeVisible bool) error {
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO git_repositories (account_id, owner, name, private, claude_visible)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (lower(owner), lower(name)) DO UPDATE SET
			account_id = EXCLUDED.account_id, owner = EXCLUDED.owner, name = EXCLUDED.name,
			private = EXCLUDED.private, claude_visible = EXCLUDED.claude_visible`,
		accountID, owner, name, private, claudeVisible)
	return err
}

// SetGitRepositoryVisibility reports false when there is no such repository.
func (db *DB) SetGitRepositoryVisibility(ctx context.Context, id string, visible bool) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `UPDATE git_repositories SET claude_visible = $2 WHERE id = $1`, id, visible)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteGitRepository stops tracking a repository and forgets what was read.
func (db *DB) DeleteGitRepository(ctx context.Context, id string) (bool, error) {
	res, err := db.conn.ExecContext(ctx, `DELETE FROM git_repositories WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SetGitRepositoryError records a failed read. What was read before stays.
func (db *DB) SetGitRepositoryError(ctx context.Context, id, reason string, at time.Time) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE git_repositories SET last_error_reason = $2, last_error_at = $3 WHERE id = $1`, id, reason, at)
	return err
}

// GitOpenPulls returns what is stored of the open pull requests, by number.
func (db *DB) GitOpenPulls(ctx context.Context, repositoryID string) (map[int]GitStoredPull, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT p.number, p.head_sha, u.package, u.ecosystem, u.from_version, u.to_version, u.scope
		FROM git_pull_requests p LEFT JOIN git_pr_updates u ON u.pull_request_id = p.id
		WHERE p.repository_id = $1 AND p.state = 'open' ORDER BY p.number, u.id`, repositoryID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int]GitStoredPull{}
	for rows.Next() {
		var number int
		var sha string
		var pkg, eco, from, to, scope sql.NullString
		if err := rows.Scan(&number, &sha, &pkg, &eco, &from, &to, &scope); err != nil {
			return nil, err
		}
		p := out[number]
		p.HeadSHA = sha
		if pkg.Valid {
			p.Updates = append(p.Updates, models.GitDependencyUpdate{
				Package: pkg.String, Ecosystem: eco.String, FromVersion: from.String, ToVersion: to.String, Scope: scope.String,
			})
		}
		out[number] = p
	}
	return out, rows.Err()
}

// SaveGitPulls writes one successful read of a repository: the open pull
// requests, those no longer open, and the time of the read. A repository that
// turned private is no longer visible by Claude. Nothing is written once the
// repository is removed.
func (db *DB) SaveGitPulls(ctx context.Context, repositoryID string, private bool, open []GitPullRow, closed []GitClosedPull, at time.Time) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE git_repositories SET claude_visible = claude_visible AND (private OR NOT $2), private = $2, last_read_at = $3, last_error_reason = '', last_error_at = NULL
		WHERE id = $1`, repositoryID, private, at)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	for _, p := range open {
		var id int64
		// GitHub computes the conflicts after the first question: an unknown
		// answer keeps the last one of the same commit.
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO git_pull_requests AS o (repository_id, number, title, author, author_is_bot, base_ref, head_ref,
				head_sha, draft, ci_state, mergeable, body, body_truncated, updates_read, created_at, updated_at, head_seen_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
			ON CONFLICT (repository_id, number) DO UPDATE SET
				title = EXCLUDED.title, author = EXCLUDED.author, author_is_bot = EXCLUDED.author_is_bot,
				base_ref = EXCLUDED.base_ref, head_ref = EXCLUDED.head_ref, head_sha = EXCLUDED.head_sha,
				draft = EXCLUDED.draft, ci_state = EXCLUDED.ci_state,
				mergeable = CASE WHEN EXCLUDED.mergeable = 'unknown' AND o.head_sha = EXCLUDED.head_sha
					THEN o.mergeable ELSE EXCLUDED.mergeable END,
				body = EXCLUDED.body, body_truncated = EXCLUDED.body_truncated, updates_read = EXCLUDED.updates_read,
				created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at, state = 'open', closed_at = NULL,
				head_seen_at = CASE WHEN o.head_sha = EXCLUDED.head_sha THEN o.head_seen_at ELSE EXCLUDED.head_seen_at END
			RETURNING id`,
			repositoryID, p.Number, p.Title, p.Author, p.Bot, p.BaseRef, p.HeadRef, p.HeadSHA, p.Draft, p.CIState,
			p.Mergeable, p.Body, p.BodyTruncated, p.UpdatesRead, p.CreatedAt, p.UpdatedAt, at).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM git_pr_updates WHERE pull_request_id = $1`, id); err != nil {
			return err
		}
		for _, u := range p.Updates {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO git_pr_updates (pull_request_id, ecosystem, package, from_version, to_version, scope)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				id, u.Ecosystem, u.Package, u.FromVersion, u.ToVersion, u.Scope); err != nil {
				return err
			}
		}
	}
	for _, c := range closed {
		if _, err := tx.ExecContext(ctx, `
			UPDATE git_pull_requests SET state = $3, closed_at = $4 WHERE repository_id = $1 AND number = $2`,
			repositoryID, c.Number, c.State, c.ClosedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveGitAlerts replaces the open alerts of a repository when they were read
// (active or disabled); otherwise only the state is recorded.
func (db *DB) SaveGitAlerts(ctx context.Context, repositoryID, state string, alerts []models.GitDependencyAlert) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE git_repositories SET alerts_state = $2 WHERE id = $1`, repositoryID, state)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if state == models.GitAlertsActive || state == models.GitAlertsDisabled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM git_alerts WHERE repository_id = $1`, repositoryID); err != nil {
			return err
		}
		for _, a := range alerts {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO git_alerts (repository_id, number, ecosystem, package, manifest_path, scope, severity,
					identifiers, summary, vulnerable_range, fixed_version, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
				ON CONFLICT (repository_id, number) DO NOTHING`,
				repositoryID, a.Number, a.Ecosystem, a.Package, a.ManifestPath, a.Scope, a.Severity,
				pq.Array(a.Identifiers), a.Summary, a.VulnerableRange, a.FixedVersion, a.CreatedAt); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ListGitAlerts returns the open alerts of a repository, without their address.
func (db *DB) ListGitAlerts(ctx context.Context, repositoryID string) ([]models.GitDependencyAlert, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT number, ecosystem, package, manifest_path, scope, severity, identifiers, summary,
		       vulnerable_range, fixed_version, created_at
		FROM git_alerts WHERE repository_id = $1
		ORDER BY array_position(ARRAY['critical', 'high', 'medium', 'low'], severity::text), package, number`, repositoryID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.GitDependencyAlert{}
	for rows.Next() {
		var a models.GitDependencyAlert
		if err := rows.Scan(&a.Number, &a.Ecosystem, &a.Package, &a.ManifestPath, &a.Scope, &a.Severity,
			pq.Array(&a.Identifiers), &a.Summary, &a.VulnerableRange, &a.FixedVersion, &a.CreatedAt); err != nil {
			return nil, err
		}
		if a.Identifiers == nil {
			a.Identifiers = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// gitToExamine is the only definition of a pull request waiting for an
// examination, over p (the pull request), r (its repository) and c (its check).
const gitToExamine = `(p.state = 'open' AND p.author_is_bot AND p.updates_read <> 'not_applicable' AND r.claude_visible
	AND (c.pull_request_id IS NULL OR c.head_sha <> p.head_sha))`

// ListGitPulls returns the open pull requests of the tracked repositories,
// newest first; with id above 0, that one only, open or not. claudeOnly keeps
// those of the repositories visible by Claude.
func (db *DB) ListGitPulls(ctx context.Context, id int64, claudeOnly bool) ([]GitPullRow, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT p.id, p.repository_id, r.owner || '/' || r.name, p.number, p.title, p.author, p.author_is_bot,
		       p.draft, p.ci_state, p.mergeable, p.state, p.base_ref, p.head_ref, p.head_sha,
		       p.created_at, p.updated_at, p.updates_read,
		       CASE WHEN $1 > 0 THEN p.body ELSE '' END, p.body_truncated,
		       r.claude_visible, `+gitToExamine+`,
		       c.head_sha, c.result, c.reason, c.checked_at, c.checked_by
		FROM git_pull_requests p JOIN git_repositories r ON r.id = p.repository_id
		LEFT JOIN git_pr_checks c ON c.pull_request_id = p.id
		WHERE CASE WHEN $1 > 0 THEN p.id = $1 ELSE p.state = 'open' END AND (r.claude_visible OR NOT $2)
		ORDER BY p.created_at DESC, p.id DESC`, id, claudeOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []GitPullRow{}
	index := map[int64]int{}
	for rows.Next() {
		var p GitPullRow
		p.Updates = []models.GitDependencyUpdate{}
		var sha, result, reason, by sql.NullString
		var at sql.NullTime
		if err := rows.Scan(&p.ID, &p.RepositoryID, &p.Repository, &p.Number, &p.Title, &p.Author, &p.Bot,
			&p.Draft, &p.CIState, &p.Mergeable, &p.State, &p.BaseRef, &p.HeadRef, &p.HeadSHA,
			&p.CreatedAt, &p.UpdatedAt, &p.UpdatesRead, &p.Body, &p.BodyTruncated,
			&p.ClaudeVisible, &p.ToExamine, &sha, &result, &reason, &at, &by); err != nil {
			return nil, err
		}
		if sha.Valid {
			p.Check = &models.GitPullCheck{HeadSHA: sha.String, Result: result.String, Reason: reason.String,
				CheckedAt: at.Time, CheckedBy: by.String, Outdated: sha.String != p.HeadSHA}
		}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	updates, err := db.conn.QueryContext(ctx, `
		SELECT u.pull_request_id, u.ecosystem, u.package, u.from_version, u.to_version, u.scope
		FROM git_pr_updates u JOIN git_pull_requests p ON p.id = u.pull_request_id
		WHERE CASE WHEN $1 > 0 THEN p.id = $1 ELSE p.state = 'open' END
		ORDER BY u.id`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = updates.Close() }()
	for updates.Next() {
		var pr int64
		var u models.GitDependencyUpdate
		if err := updates.Scan(&pr, &u.Ecosystem, &u.Package, &u.FromVersion, &u.ToVersion, &u.Scope); err != nil {
			return nil, err
		}
		if i, ok := index[pr]; ok {
			out[i].Updates = append(out[i].Updates, u)
		}
	}
	return out, updates.Err()
}

// PurgeGitPulls forgets the pull requests closed before the given time.
func (db *DB) PurgeGitPulls(ctx context.Context, before time.Time) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM git_pull_requests WHERE state <> 'open' AND closed_at < $1`, before)
	return err
}

// CountGitWaiting counts the pull requests to examine whose commit was first
// read before the given time. It is 0 while none was ever examined: there is no
// task to be late.
func (db *DB) CountGitWaiting(ctx context.Context, before time.Time) (int, error) {
	var n int
	err := db.conn.QueryRowContext(ctx, `
		SELECT count(*) FROM git_pull_requests p JOIN git_repositories r ON r.id = p.repository_id
		LEFT JOIN git_pr_checks c ON c.pull_request_id = p.id
		WHERE p.head_seen_at < $1 AND EXISTS (SELECT 1 FROM git_pr_checks) AND `+gitToExamine, before).Scan(&n)
	return n, err
}

// ListGitClaudeAlerts returns the open alerts of the repositories visible by
// Claude, with the name of their repository and without their address.
func (db *DB) ListGitClaudeAlerts(ctx context.Context) (map[string][]models.GitDependencyAlert, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT r.owner || '/' || r.name, a.number, a.ecosystem, a.package, a.manifest_path, a.scope, a.severity,
		       a.identifiers, a.summary, a.vulnerable_range, a.fixed_version, a.created_at
		FROM git_alerts a JOIN git_repositories r ON r.id = a.repository_id
		WHERE r.claude_visible
		ORDER BY a.number`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string][]models.GitDependencyAlert{}
	for rows.Next() {
		var repository string
		var a models.GitDependencyAlert
		if err := rows.Scan(&repository, &a.Number, &a.Ecosystem, &a.Package, &a.ManifestPath, &a.Scope, &a.Severity,
			pq.Array(&a.Identifiers), &a.Summary, &a.VulnerableRange, &a.FixedVersion, &a.CreatedAt); err != nil {
			return nil, err
		}
		if a.Identifiers == nil {
			a.Identifiers = []string{}
		}
		out[repository] = append(out[repository], a)
	}
	return out, rows.Err()
}

// GitCheckTarget is what an examination is checked against.
type GitCheckTarget struct {
	Repository, HeadSHA, State string
	Number                     int
}

// GitCheckTx is one examination, with its audit entry.
type GitCheckTx struct{ tx *sql.Tx }

// InGitCheckTx runs fn in a transaction.
func (db *DB) InGitCheckTx(ctx context.Context, fn func(*GitCheckTx) error) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(&GitCheckTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// Target locks a pull request of a repository visible by Claude, so that a read
// of GitHub cannot move its commit meanwhile. sql.ErrNoRows for any other. The
// repository is locked first, as SaveGitPulls does: the other order can deadlock.
func (t *GitCheckTx) Target(ctx context.Context, id int64) (*GitCheckTarget, error) {
	var out GitCheckTarget
	if err := t.tx.QueryRowContext(ctx, `
		SELECT owner || '/' || name FROM git_repositories
		WHERE id = (SELECT repository_id FROM git_pull_requests WHERE id = $1) AND claude_visible FOR SHARE`, id).
		Scan(&out.Repository); err != nil {
		return nil, err
	}
	if err := t.tx.QueryRowContext(ctx,
		`SELECT number, head_sha, state FROM git_pull_requests WHERE id = $1 FOR UPDATE`, id).
		Scan(&out.Number, &out.HeadSHA, &out.State); err != nil {
		return nil, err
	}
	return &out, nil
}

// Check returns the latest examination, nil before the first one.
func (t *GitCheckTx) Check(ctx context.Context, id int64) (*models.GitPullCheck, error) {
	var c models.GitPullCheck
	err := t.tx.QueryRowContext(ctx,
		`SELECT head_sha, result, reason, checked_at, checked_by FROM git_pr_checks WHERE pull_request_id = $1`, id).
		Scan(&c.HeadSHA, &c.Result, &c.Reason, &c.CheckedAt, &c.CheckedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (t *GitCheckTx) SaveCheck(ctx context.Context, id int64, c models.GitPullCheck) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO git_pr_checks (pull_request_id, head_sha, result, reason, checked_at, checked_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (pull_request_id) DO UPDATE SET head_sha = EXCLUDED.head_sha, result = EXCLUDED.result,
			reason = EXCLUDED.reason, checked_at = EXCLUDED.checked_at, checked_by = EXCLUDED.checked_by`,
		id, c.HeadSHA, c.Result, c.Reason, c.CheckedAt, c.CheckedBy)
	return err
}

// Audit files the entry of the change: without it, nothing is written.
func (t *GitCheckTx) Audit(ctx context.Context, username, action, ip, details string) error {
	_, err := insertAuditLog(ctx, t.tx, username, action, "", ip, details, "success")
	return err
}
