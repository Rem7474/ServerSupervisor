package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

// UPSConnectionFull is a connection with its password. Reserved for the code
// that talks to upsd, never returned to API clients.
type UPSConnectionFull struct {
	models.UPSConnection
	Password string `json:"-"`
}

// UPSRecord is a UPS as stored: what was last read from upsd, and since when
// each condition lasts. services/ups turns it into a models.UPS.
type UPSRecord struct {
	ID                  string
	ConnectionID        string
	ConnectionName      string
	ConnectionEnabled   bool
	ConnectionPolledAt  *time.Time // last attempt to read the server, failed or not
	Name                string
	Description         string
	CommState           string
	Status              string
	Variables           map[string]string
	OnBatterySince      *time.Time
	LowBatterySince     *time.Time
	ReplaceBatterySince *time.Time
	CommLostSince       *time.Time
	LastOKAt            *time.Time
	Hosts               []models.UPSHost
}

// Both read what upsConnectionDest expects, in its order.
const (
	listUPSConnectionsQuery = `
		SELECT c.id, c.name, c.host, c.port, c.username, c.password <> '', c.enabled, c.poll_interval_sec,
		c.last_error_reason, c.last_error, c.last_error_at, c.last_success_at, c.created_at, c.updated_at,
		(SELECT COUNT(*) FROM ups_devices d WHERE d.connection_id = c.id)
		FROM ups_connections c ORDER BY c.name, c.id`
	getUPSConnectionQuery = `
		SELECT c.id, c.name, c.host, c.port, c.username, c.password <> '', c.enabled, c.poll_interval_sec,
		c.last_error_reason, c.last_error, c.last_error_at, c.last_success_at, c.created_at, c.updated_at,
		(SELECT COUNT(*) FROM ups_devices d WHERE d.connection_id = c.id),
			c.password
		FROM ups_connections c WHERE c.id = $1`
)

func upsConnectionDest(c *models.UPSConnection) []any {
	return []any{&c.ID, &c.Name, &c.Host, &c.Port, &c.Username, &c.HasPassword, &c.Enabled, &c.PollIntervalSec,
		&c.LastErrorReason, &c.LastError, &c.LastErrorAt, &c.LastSuccessAt, &c.CreatedAt, &c.UpdatedAt, &c.UPSCount}
}

// IsUniqueViolation reports whether err is a duplicate refused by a unique index.
func IsUniqueViolation(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23505"
}

// IsForeignKeyViolation reports whether err names a row that does not exist.
func IsForeignKeyViolation(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23503"
}

// CreateUPSConnection inserts a connection and returns its id.
func (db *DB) CreateUPSConnection(ctx context.Context, r models.UPSConnectionRequest) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO ups_connections (name, host, port, username, password, enabled, poll_interval_sec)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		r.Name, r.Host, r.Port, r.Username, r.Password, r.Enabled, r.PollIntervalSec).Scan(&id)
	return id, err
}

// UpdateUPSConnection rewrites a connection. The password follows
// models.UPSConnectionRequest: empty keeps it, an empty username removes it.
func (db *DB) UpdateUPSConnection(ctx context.Context, id string, r models.UPSConnectionRequest) error {
	_, err := db.conn.ExecContext(ctx, `
		UPDATE ups_connections SET name = $2, host = $3, port = $4, username = $5::text,
			password = CASE WHEN $5::text = '' THEN '' WHEN $6::text = '' THEN password ELSE $6::text END,
			enabled = $7, poll_interval_sec = $8, updated_at = now()
		WHERE id = $1`,
		id, r.Name, r.Host, r.Port, r.Username, r.Password, r.Enabled, r.PollIntervalSec)
	return err
}

// DeleteUPSConnection removes a connection, its UPS and their history.
func (db *DB) DeleteUPSConnection(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM ups_connections WHERE id = $1`, id)
	return err
}

// ListUPSConnections returns every connection, without passwords.
func (db *DB) ListUPSConnections(ctx context.Context) ([]models.UPSConnection, error) {
	rows, err := db.conn.QueryContext(ctx, listUPSConnectionsQuery)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.UPSConnection{}
	for rows.Next() {
		var c models.UPSConnection
		if err := rows.Scan(upsConnectionDest(&c)...); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetUPSConnection returns a connection with its password, nil when unknown.
func (db *DB) GetUPSConnection(ctx context.Context, id string) (*UPSConnectionFull, error) {
	var c UPSConnectionFull
	err := db.conn.QueryRowContext(ctx, getUPSConnectionQuery, id).
		Scan(append(upsConnectionDest(&c.UPSConnection), &c.Password)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SetUPSConnectionResult records the outcome of a poll; an empty reason is a success.
func (db *DB) SetUPSConnectionResult(ctx context.Context, id, reason, detail string, at time.Time) error {
	_, err := db.conn.ExecContext(ctx, `
		UPDATE ups_connections SET last_error_reason = $2::text, last_error = $3,
			last_error_at = CASE WHEN $2::text = '' THEN last_error_at ELSE $4 END,
			last_success_at = CASE WHEN $2::text = '' THEN $4 ELSE last_success_at END
		WHERE id = $1`, id, reason, detail, at)
	return err
}

const upsRecordSelect = `
	SELECT d.id, d.connection_id, c.name, c.enabled, GREATEST(c.last_success_at, c.last_error_at), d.name, d.description, d.comm_state, d.status, d.variables,
		d.on_battery_since, d.low_battery_since, d.replace_battery_since, d.comm_lost_since, d.last_ok_at,
		COALESCE((SELECT json_agg(json_build_object('id', h.id, 'name', h.name, 'status', h.status) ORDER BY h.name, h.id)
			FROM ups_hosts l JOIN hosts h ON h.id = l.host_id WHERE l.ups_id = d.id), '[]')
	FROM ups_devices d JOIN ups_connections c ON c.id = d.connection_id`

const (
	upsRecordOrder           = ` ORDER BY c.name, d.name, d.id`
	listUPSQuery             = upsRecordSelect + upsRecordOrder
	listUPSByConnectionQuery = upsRecordSelect + ` WHERE d.connection_id = $1` + upsRecordOrder
	listUPSByHostQuery       = upsRecordSelect + ` WHERE d.id IN (SELECT ups_id FROM ups_hosts WHERE host_id = $1)` + upsRecordOrder
	getUPSQuery              = upsRecordSelect + ` WHERE d.id = $1`
)

func scanUPSRecord(row interface{ Scan(...any) error }) (UPSRecord, error) {
	var (
		u           UPSRecord
		vars, hosts []byte
	)
	if err := row.Scan(&u.ID, &u.ConnectionID, &u.ConnectionName, &u.ConnectionEnabled, &u.ConnectionPolledAt, &u.Name, &u.Description,
		&u.CommState, &u.Status, &vars, &u.OnBatterySince, &u.LowBatterySince, &u.ReplaceBatterySince,
		&u.CommLostSince, &u.LastOKAt, &hosts); err != nil {
		return u, err
	}
	if err := json.Unmarshal(vars, &u.Variables); err != nil {
		return u, err
	}
	return u, json.Unmarshal(hosts, &u.Hosts)
}

// queryUPS runs one of the constants above.
func (db *DB) queryUPS(ctx context.Context, query string, args ...any) ([]UPSRecord, error) {
	rows, err := db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []UPSRecord
	for rows.Next() {
		u, err := scanUPSRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ListUPS returns every UPS.
func (db *DB) ListUPS(ctx context.Context) ([]UPSRecord, error) {
	return db.queryUPS(ctx, listUPSQuery)
}

// ListUPSByConnection returns the UPS of one upsd server.
func (db *DB) ListUPSByConnection(ctx context.Context, connectionID string) ([]UPSRecord, error) {
	return db.queryUPS(ctx, listUPSByConnectionQuery, connectionID)
}

// ListUPSByHost returns the UPS that feed a host.
func (db *DB) ListUPSByHost(ctx context.Context, hostID string) ([]UPSRecord, error) {
	return db.queryUPS(ctx, listUPSByHostQuery, hostID)
}

// GetUPS returns a UPS, nil when unknown.
func (db *DB) GetUPS(ctx context.Context, id string) (*UPSRecord, error) {
	list, err := db.queryUPS(ctx, getUPSQuery, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// CreateUPS declares a UPS found on a connection. It has no reading yet.
func (db *DB) CreateUPS(ctx context.Context, connectionID, name, description string) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, `
		INSERT INTO ups_devices (connection_id, name, description) VALUES ($1, $2, $3)
		ON CONFLICT (connection_id, name) DO UPDATE SET description = EXCLUDED.description
		RETURNING id`, connectionID, name, description).Scan(&id)
	return id, err
}

// DeleteUPS forgets a UPS and its history.
func (db *DB) DeleteUPS(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM ups_devices WHERE id = $1`, id)
	return err
}

// SaveUPS stores what a poll learned about a UPS, with the events it caused and
// the measures to add to its curve (nil without a fresh reading), all or nothing.
func (db *DB) SaveUPS(ctx context.Context, u UPSRecord, events []models.UPSEvent, sample *models.UPSHistoryPoint) error {
	vars, err := json.Marshal(u.Variables)
	if err != nil {
		return err
	}
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE ups_devices SET description = $2, comm_state = $3, status = $4, variables = $5, on_battery_since = $6,
			low_battery_since = $7, replace_battery_since = $8, comm_lost_since = $9, last_ok_at = $10
		WHERE id = $1`,
		u.ID, u.Description, u.CommState, u.Status, string(vars), u.OnBatterySince, u.LowBatterySince,
		u.ReplaceBatterySince, u.CommLostSince, u.LastOKAt)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err // deleted since the poll started: nothing to keep
	}
	for _, e := range events {
		if err := insertUPSEvent(ctx, tx, u.ID, e); err != nil {
			return err
		}
	}
	if sample != nil {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ups_samples (ups_id, "timestamp", battery_charge, runtime_sec, battery_voltage, load_percent,
				input_voltage, output_voltage, real_power, temperature, on_battery)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) ON CONFLICT DO NOTHING`,
			u.ID, sample.Timestamp, sample.BatteryCharge, sample.RuntimeSec, sample.BatteryVoltage, sample.LoadPercent,
			sample.InputVoltage, sample.OutputVoltage, sample.RealPower, sample.Temperature, sample.OnBattery); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertUPSEvent(ctx context.Context, x execer, upsID string, e models.UPSEvent) error {
	_, err := x.ExecContext(ctx, `
		INSERT INTO ups_events (ups_id, type, occurred_at, duration_sec, battery_charge, runtime_sec, username, detail)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		upsID, e.Type, e.OccurredAt, e.DurationSec, e.BatteryCharge, e.RuntimeSec, e.Username, e.Detail)
	return err
}

// AddUPSEvent adds one line to the history of a UPS.
func (db *DB) AddUPSEvent(ctx context.Context, upsID string, e models.UPSEvent) error {
	return insertUPSEvent(ctx, db.conn, upsID, e)
}

// ListUPSEvents returns the latest events of a UPS, before the event beforeID
// when it is not 0.
func (db *DB) ListUPSEvents(ctx context.Context, upsID string, beforeID int64, limit int) ([]models.UPSEvent, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT id, type, occurred_at, duration_sec, battery_charge, runtime_sec, username, detail
		FROM ups_events WHERE ups_id = $1 AND ($2 = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, upsID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.UPSEvent{}
	for rows.Next() {
		var e models.UPSEvent
		if err := rows.Scan(&e.ID, &e.Type, &e.OccurredAt, &e.DurationSec, &e.BatteryCharge, &e.RuntimeSec, &e.Username, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DeleteUPSEventsBefore trims the histories.
func (db *DB) DeleteUPSEventsBefore(ctx context.Context, before time.Time) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM ups_events WHERE occurred_at < $1`, before)
	return err
}

// GetUPSHistory averages the readings since a date by slices of bucketSec.
func (db *DB) GetUPSHistory(ctx context.Context, upsID string, since time.Time, bucketSec int) ([]models.UPSHistoryPoint, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT to_timestamp(floor(extract(epoch FROM "timestamp") / $3) * $3) AS bucket,
			AVG(battery_charge), AVG(runtime_sec), AVG(battery_voltage), AVG(load_percent), AVG(input_voltage),
			AVG(output_voltage), AVG(real_power), AVG(temperature), COALESCE(BOOL_OR(on_battery), FALSE)
		FROM ups_samples WHERE ups_id = $1 AND "timestamp" >= $2
		GROUP BY bucket ORDER BY bucket`, upsID, since, bucketSec)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.UPSHistoryPoint{}
	for rows.Next() {
		var p models.UPSHistoryPoint
		if err := rows.Scan(&p.Timestamp, &p.BatteryCharge, &p.RuntimeSec, &p.BatteryVoltage, &p.LoadPercent, &p.InputVoltage,
			&p.OutputVoltage, &p.RealPower, &p.Temperature, &p.OnBattery); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetUPSHosts replaces the machines fed by a UPS.
func (db *DB) SetUPSHosts(ctx context.Context, upsID string, hostIDs []string) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ups_hosts WHERE ups_id = $1`, upsID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ups_hosts (ups_id, host_id) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`,
		upsID, pq.Array(hostIDs)); err != nil {
		return err
	}
	return tx.Commit()
}

// UPSExists tells whether a UPS is known; id comes from a request, as is.
func (db *DB) UPSExists(ctx context.Context, id string) (bool, error) {
	return db.exists(ctx, `SELECT EXISTS(SELECT 1 FROM ups_devices WHERE id::text = $1)`, id)
}

// ListAlertUPS returns the UPS an alert rule can name.
func (db *DB) ListAlertUPS(ctx context.Context) ([]models.AlertScopeOption, error) {
	list, err := db.ListUPS(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.AlertScopeOption, 0, len(list))
	for _, u := range list {
		out = append(out, models.AlertScopeOption{ID: u.ID, Label: u.Name + " (" + u.ConnectionName + ")"})
	}
	return out, nil
}
