package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

// VulnItem is a stored vulnerability with what the interface does not see.
type VulnItem struct {
	models.Vulnerability
	ProductKey string
	DueFrom    time.Time
}

// VulnIdentifier is where an identifier is already known.
type VulnIdentifier struct {
	ProductKey, Identifier, Product string
	ItemID                          int64
}

// VulnMachineRow is a machine to link to a vulnerability.
type VulnMachineRow struct {
	TargetID, Name, InstalledVersion string
}

// VulnRunRow is a stored pass.
type VulnRunRow struct {
	models.VulnRun
	UndetailedP3 int
}

// VulnTx is one change of the security watch, with its audit entry.
type VulnTx struct{ tx *sql.Tx }

// InVulnTx runs fn in a transaction. The changes are made one at a time, so
// that two writes of the same vulnerability cannot both create it.
func (db *DB) InVulnTx(ctx context.Context, fn func(*VulnTx) error) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('vulnwatch'))`); err != nil {
		return err
	}
	if err := fn(&VulnTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// readVulnItems reads one item, or every one when id is 0; active keeps those
// that are open or to be checked.
func readVulnItems(ctx context.Context, q querier, id int64, active bool) ([]VulnItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, i.product, i.product_key, i.location, i.priority, i.status, i.status_reason,
		       i.installed_version, i.fixed_version, i.action, i.sources,
		       i.first_seen_at, i.updated_at, i.last_checked_at, i.due_from, i.closed_at,
		       i.risk_accepted_at, i.risk_accepted_by, i.risk_reason, i.risk_priority, to_char(i.risk_review_on, 'YYYY-MM-DD'),
		       i.owner_comment, i.owner_updated_at,
		       ARRAY(SELECT n.identifier FROM vulnwatch_identifiers n WHERE n.item_id = i.id ORDER BY n.identifier)
		FROM vulnwatch_items i
		WHERE ($1 = 0 OR i.id = $1) AND (NOT $2 OR i.status IN ('open', 'to_check'))
		ORDER BY i.id`, id, active)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []VulnItem{}
	index := map[int64]int{}
	for rows.Next() {
		v := VulnItem{}
		v.Machines = []models.VulnMachine{}
		var acceptedAt *time.Time
		var d models.VulnDecision
		if err := rows.Scan(&v.ID, &v.Product, &v.ProductKey, &v.Location, &v.Priority, &v.Status, &v.StatusReason,
			&v.InstalledVersion, &v.FixedVersion, &v.Action, pq.Array(&v.Sources),
			&v.FirstSeenAt, &v.UpdatedAt, &v.LastCheckedAt, &v.DueFrom, &v.ClosedAt,
			&acceptedAt, &d.AcceptedBy, &d.Reason, &d.Priority, &d.ReviewOn, &v.OwnerComment, &v.OwnerUpdatedAt,
			pq.Array(&v.Identifiers)); err != nil {
			return nil, err
		}
		if v.Sources == nil {
			v.Sources = []string{}
		}
		if acceptedAt != nil {
			d.AcceptedAt = *acceptedAt
			v.Decision = &d
		}
		index[v.ID] = len(items)
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	machines, err := q.QueryContext(ctx, `
		SELECT m.item_id, m.target_id, COALESCE(h.name, t.name, m.target_name), COALESCE(t.kind, ''), m.installed_version
		FROM vulnwatch_item_targets m
		LEFT JOIN inventory_targets t ON t.id = m.target_id
		LEFT JOIN hosts h ON h.id = t.host_id
		WHERE $1 = 0 OR m.item_id = $1
		ORDER BY m.id`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = machines.Close() }()
	for machines.Next() {
		var item int64
		var m models.VulnMachine
		if err := machines.Scan(&item, &m.HostID, &m.Name, &m.Kind, &m.InstalledVersion); err != nil {
			return nil, err
		}
		if i, ok := index[item]; ok {
			items[i].Machines = append(items[i].Machines, m)
		}
	}
	return items, machines.Err()
}

// ListVulnItems reads the vulnerabilities, or only the open and to be checked.
func (db *DB) ListVulnItems(ctx context.Context, active bool) ([]VulnItem, error) {
	return readVulnItems(ctx, db.conn, 0, active)
}

// Item returns sql.ErrNoRows for an unknown id.
func (t *VulnTx) Item(ctx context.Context, id int64) (*VulnItem, error) {
	if id <= 0 {
		return nil, sql.ErrNoRows
	}
	items, err := readVulnItems(ctx, t.tx, id, false)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, sql.ErrNoRows
	}
	return &items[0], nil
}

// Identifiers says where any of these identifiers is already known.
func (t *VulnTx) Identifiers(ctx context.Context, identifiers []string) ([]VulnIdentifier, error) {
	rows, err := t.tx.QueryContext(ctx, `
		SELECT n.product_key, n.identifier, i.product, n.item_id
		FROM vulnwatch_identifiers n JOIN vulnwatch_items i ON i.id = n.item_id
		WHERE n.identifier = ANY($1)
		ORDER BY n.item_id, n.identifier`, pq.Array(identifiers))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []VulnIdentifier
	for rows.Next() {
		var n VulnIdentifier
		if err := rows.Scan(&n.ProductKey, &n.Identifier, &n.Product, &n.ItemID); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (t *VulnTx) CountItems(ctx context.Context) (int, error) {
	var n int
	err := t.tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM vulnwatch_items`).Scan(&n)
	return n, err
}

// InsertItem stores a new vulnerability, without its identifiers and machines,
// and returns its id.
func (t *VulnTx) InsertItem(ctx context.Context, v *VulnItem) (int64, error) {
	var id int64
	err := t.tx.QueryRowContext(ctx, `
		INSERT INTO vulnwatch_items (product, product_key, location, priority, status, status_reason,
			installed_version, fixed_version, action, sources, first_seen_at, updated_at, last_checked_at, due_from, closed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id`,
		v.Product, v.ProductKey, v.Location, v.Priority, v.Status, v.StatusReason,
		v.InstalledVersion, v.FixedVersion, v.Action, pq.Array(v.Sources), v.FirstSeenAt, v.UpdatedAt, v.LastCheckedAt, v.DueFrom, v.ClosedAt,
	).Scan(&id)
	return id, err
}

// UpdateItem rewrites an item. A change of product moves its identifiers along.
func (t *VulnTx) UpdateItem(ctx context.Context, v *VulnItem) error {
	if _, err := t.tx.ExecContext(ctx, `
		UPDATE vulnwatch_items SET product = $2, product_key = $3, location = $4, priority = $5, status = $6, status_reason = $7,
			installed_version = $8, fixed_version = $9, action = $10, sources = $11,
			updated_at = $12, last_checked_at = $13, due_from = $14, closed_at = $15
		WHERE id = $1`,
		v.ID, v.Product, v.ProductKey, v.Location, v.Priority, v.Status, v.StatusReason,
		v.InstalledVersion, v.FixedVersion, v.Action, pq.Array(v.Sources), v.UpdatedAt, v.LastCheckedAt, v.DueFrom, v.ClosedAt,
	); err != nil {
		return err
	}
	_, err := t.tx.ExecContext(ctx,
		`UPDATE vulnwatch_identifiers SET product_key = $2 WHERE item_id = $1 AND product_key <> $2`, v.ID, v.ProductKey)
	return err
}

// TouchItem records a write that changed nothing.
func (t *VulnTx) TouchItem(ctx context.Context, id int64, at time.Time) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE vulnwatch_items SET last_checked_at = $2 WHERE id = $1`, id, at)
	return err
}

func (t *VulnTx) AddIdentifiers(ctx context.Context, itemID int64, productKey string, identifiers []string) error {
	_, err := t.tx.ExecContext(ctx,
		`INSERT INTO vulnwatch_identifiers (product_key, identifier, item_id) SELECT $1, unnest($2::text[]), $3`,
		productKey, pq.Array(identifiers), itemID)
	return err
}

func (t *VulnTx) ReplaceMachines(ctx context.Context, itemID int64, machines []VulnMachineRow) error {
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM vulnwatch_item_targets WHERE item_id = $1`, itemID); err != nil {
		return err
	}
	for _, m := range machines {
		if _, err := t.tx.ExecContext(ctx,
			`INSERT INTO vulnwatch_item_targets (item_id, target_id, target_name, installed_version) VALUES ($1, $2, $3, $4)`,
			itemID, m.TargetID, m.Name, m.InstalledVersion); err != nil {
			return err
		}
	}
	return nil
}

// GetInventoryTargetName returns sql.ErrNoRows for an unknown target.
func (db *DB) GetInventoryTargetName(ctx context.Context, id string) (string, error) {
	var name string
	err := db.conn.QueryRowContext(ctx,
		`SELECT COALESCE(h.name, t.name) FROM inventory_targets t LEFT JOIN hosts h ON h.id = t.host_id WHERE t.id = $1`, id).Scan(&name)
	return name, err
}

// selectVulnRuns reads the pass of day $1, or the latest ones when it is empty.
const selectVulnRuns = `
	SELECT to_char(run_date, 'YYYY-MM-DD'), verdict, unverified, count_p0, count_p1, count_p2, count_p3,
	       undetailed_p3, recorded_at, recorded_by
	FROM vulnwatch_runs
	WHERE $1 = '' OR run_date = NULLIF($1, '')::date
	ORDER BY run_date DESC LIMIT $2`

// scanVulnRun reads one row of selectVulnRuns.
func scanVulnRun(row interface{ Scan(...any) error }) (*VulnRunRow, error) {
	var r VulnRunRow
	if err := row.Scan(&r.RunDate, &r.Verdict, pq.Array(&r.NotVerified), &r.Counts.P0, &r.Counts.P1, &r.Counts.P2, &r.Counts.P3,
		&r.UndetailedP3, &r.RecordedAt, &r.RecordedBy); err != nil {
		return nil, err
	}
	if r.NotVerified == nil {
		r.NotVerified = []string{}
	}
	return &r, nil
}

// ListVulnRuns returns the latest passes, newest first.
func (db *DB) ListVulnRuns(ctx context.Context, limit int) ([]VulnRunRow, error) {
	rows, err := db.conn.QueryContext(ctx, selectVulnRuns, "", limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []VulnRunRow{}
	for rows.Next() {
		r, err := scanVulnRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ActiveItems reads the open and to be checked vulnerabilities.
func (t *VulnTx) ActiveItems(ctx context.Context) ([]VulnItem, error) {
	return readVulnItems(ctx, t.tx, 0, true)
}

// Run returns sql.ErrNoRows when that day has no pass.
func (t *VulnTx) Run(ctx context.Context, date string) (*VulnRunRow, error) {
	return scanVulnRun(t.tx.QueryRowContext(ctx, selectVulnRuns, date, 1))
}

func (t *VulnTx) SaveRun(ctx context.Context, r *VulnRunRow) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO vulnwatch_runs (run_date, verdict, unverified, count_p0, count_p1, count_p2, count_p3, undetailed_p3, recorded_at, recorded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (run_date) DO UPDATE SET verdict = EXCLUDED.verdict, unverified = EXCLUDED.unverified,
			count_p0 = EXCLUDED.count_p0, count_p1 = EXCLUDED.count_p1, count_p2 = EXCLUDED.count_p2, count_p3 = EXCLUDED.count_p3,
			undetailed_p3 = EXCLUDED.undetailed_p3, recorded_at = EXCLUDED.recorded_at, recorded_by = EXCLUDED.recorded_by`,
		r.RunDate, r.Verdict, pq.Array(r.NotVerified), r.Counts.P0, r.Counts.P1, r.Counts.P2, r.Counts.P3,
		r.UndetailedP3, r.RecordedAt, r.RecordedBy)
	return err
}

// readVulnContext gives an empty context at version 0 when none was written.
func readVulnContext(ctx context.Context, q querier) (*models.VulnContext, error) {
	var c models.VulnContext
	err := q.QueryRowContext(ctx, `SELECT body, version, updated_at, updated_by FROM vulnwatch_context`).
		Scan(&c.Body, &c.Version, &c.UpdatedAt, &c.UpdatedBy)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &c, nil
}

func (db *DB) GetVulnContext(ctx context.Context) (*models.VulnContext, error) {
	return readVulnContext(ctx, db.conn)
}

func (t *VulnTx) Context(ctx context.Context) (*models.VulnContext, error) {
	return readVulnContext(ctx, t.tx)
}

func (t *VulnTx) SaveContext(ctx context.Context, c *models.VulnContext) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO vulnwatch_context (id, body, version, updated_at, updated_by) VALUES (1, $1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET body = EXCLUDED.body, version = EXCLUDED.version,
			updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by`,
		c.Body, c.Version, c.UpdatedAt, c.UpdatedBy)
	return err
}

// The owner's columns are written below only, never by UpdateItem.

// SetDecision stores the accepted risk of an item; nil removes it.
func (t *VulnTx) SetDecision(ctx context.Context, id int64, d *models.VulnDecision, at time.Time) error {
	var acceptedAt *time.Time
	var reviewOn *string
	var by, reason, priority string
	if d != nil {
		acceptedAt, reviewOn, by, reason, priority = &d.AcceptedAt, d.ReviewOn, d.AcceptedBy, d.Reason, d.Priority
	}
	_, err := t.tx.ExecContext(ctx, `
		UPDATE vulnwatch_items SET risk_accepted_at = $2, risk_accepted_by = $3, risk_reason = $4, risk_priority = $5,
			risk_review_on = $6, owner_updated_at = $7
		WHERE id = $1`, id, acceptedAt, by, reason, priority, reviewOn, at)
	return err
}

func (t *VulnTx) SetComment(ctx context.Context, id int64, comment string, at time.Time) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE vulnwatch_items SET owner_comment = $2, owner_updated_at = $3 WHERE id = $1`, id, comment, at)
	return err
}

// DeleteItem removes a line with its identifiers and machines.
func (t *VulnTx) DeleteItem(ctx context.Context, id int64) error {
	_, err := t.tx.ExecContext(ctx, `DELETE FROM vulnwatch_items WHERE id = $1`, id)
	return err
}

// Audit files the entry of the change: without it, nothing is written.
func (t *VulnTx) Audit(ctx context.Context, username, action, ip, details string) error {
	_, err := insertAuditLog(ctx, t.tx, username, action, "", ip, details, "success")
	return err
}

// HasVulnWatch reports whether the security watch holds anything, or an
// application was given one of its rights and still has it.
func (db *DB) HasVulnWatch(ctx context.Context, scopes []string) (bool, error) {
	var used bool
	err := db.conn.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM vulnwatch_items)
		    OR EXISTS (SELECT 1 FROM vulnwatch_runs)
		    OR EXISTS (SELECT 1 FROM vulnwatch_context WHERE body <> '')
		    OR EXISTS (SELECT 1 FROM oauth_grants
		               WHERE revoked_at IS NULL AND expires_at > now() AND string_to_array(scope, ' ') && $1::text[])`,
		pq.Array(scopes)).Scan(&used)
	return used, err
}

// Links between lines of the watch and pull requests. claudeOnly keeps those of
// the repositories visible by Claude: a hidden one is neither read, removed nor
// added through them.

func (db *DB) ListVulnPulls(ctx context.Context, claudeOnly bool) (map[int64][]models.VulnPullRequest, error) {
	return readVulnPulls(ctx, db.conn, 0, claudeOnly)
}

// readVulnPulls reads the links of one line, or of every one when item is 0.
func readVulnPulls(ctx context.Context, q querier, item int64, claudeOnly bool) (map[int64][]models.VulnPullRequest, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT l.item_id, p.id, r.owner || '/' || r.name, p.number, p.title, p.state
		FROM vulnwatch_item_prs l
		JOIN git_pull_requests p ON p.id = l.pull_request_id
		JOIN git_repositories r ON r.id = p.repository_id
		WHERE ($1 = 0 OR l.item_id = $1) AND (r.claude_visible OR NOT $2)
		ORDER BY lower(r.owner), lower(r.name), p.number`, item, claudeOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]models.VulnPullRequest{}
	for rows.Next() {
		var id int64
		var p models.VulnPullRequest
		if err := rows.Scan(&id, &p.ID, &p.Repository, &p.Number, &p.Title, &p.State); err != nil {
			return nil, err
		}
		out[id] = append(out[id], p)
	}
	return out, rows.Err()
}

// VisiblePulls returns which of these ids are pull requests visible by Claude.
func (t *VulnTx) VisiblePulls(ctx context.Context, ids []int64) ([]int64, error) {
	rows, err := t.tx.QueryContext(ctx, `
		SELECT p.id FROM git_pull_requests p JOIN git_repositories r ON r.id = p.repository_id
		WHERE p.id = ANY($1) AND r.claude_visible`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LinkedPulls returns the visible pull requests linked to a line.
func (t *VulnTx) LinkedPulls(ctx context.Context, item int64) ([]int64, error) {
	links, err := readVulnPulls(ctx, t.tx, item, true)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, p := range links[item] {
		out = append(out, p.ID)
	}
	return out, nil
}

// ReplacePulls replaces the visible links of a line; the hidden ones stay.
func (t *VulnTx) ReplacePulls(ctx context.Context, item int64, ids []int64) error {
	if _, err := t.tx.ExecContext(ctx, `
		DELETE FROM vulnwatch_item_prs l USING git_pull_requests p, git_repositories r
		WHERE l.item_id = $1 AND p.id = l.pull_request_id AND r.id = p.repository_id AND r.claude_visible`, item); err != nil {
		return err
	}
	// A repository hidden meanwhile keeps its link.
	_, err := t.tx.ExecContext(ctx,
		`INSERT INTO vulnwatch_item_prs (item_id, pull_request_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`,
		item, pq.Array(ids))
	return err
}
