package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"github.com/serversupervisor/server/internal/models"
)

var (
	// ErrOAuthInvalid covers every code or refresh token that opens nothing:
	// unknown, expired, revoked, or whose account lost its right.
	ErrOAuthInvalid = errors.New("oauth: invalid code or token")
	// ErrOAuthReuse is a code or refresh token presented after it was used: the
	// authorization it belongs to has just been revoked.
	ErrOAuthReuse = errors.New("oauth: code or token already used")
	// ErrOAuthScopeChanged is a change of rights decided on rights that have
	// changed since.
	ErrOAuthScopeChanged = errors.New("oauth: rights changed meanwhile")
)

// Reasons stored with a revoked authorization.
const (
	OAuthRevokedByUser         = "user"
	OAuthRevokedCodeReplay     = "code_replay"
	OAuthRevokedTokenReuse     = "token_reuse"
	OAuthRevokedRightRemoved   = "right_removed"
	OAuthRevokedPasswordChange = "password_change"
	OAuthRevokedAllSessions    = "revoke_all_sessions"
)

// OAuthAuthRequest is an authorization request, from /oauth/authorize to the
// exchange of its code.
type OAuthAuthRequest struct {
	ID, ClientID, ClientName, RedirectURI string
	State, CodeChallenge, Scope, Resource string
	CreatedAt, ExpiresAt                  time.Time
}

// OAuthSecret is a code or token as stored: a public lookup part and a hash.
type OAuthSecret struct {
	Prefix, Hash string
	ExpiresAt    time.Time
}

// OAuthTokens is the pair issued together.
type OAuthTokens struct {
	Access, Refresh OAuthSecret
}

// OAuthGrantRecord is an authorization as the token endpoint needs it.
type OAuthGrantRecord struct {
	ID, Username, ClientID, ClientName, Scope, Resource string
	UserID                                              int64
	ExpiresAt                                           time.Time
}

// OAuthAccessRecord is what an access token resolves to.
type OAuthAccessRecord struct {
	OAuthGrantRecord
	Hash           string
	Role           string
	TokenExpiresAt time.Time
}

// OAuthClient is an MCP client that registered itself.
type OAuthClient struct {
	ID, Name     string
	RedirectURIs []string
	CreatedAt    time.Time
}

// CreateOAuthClient records a client. Past maxUnused clients that nobody
// authorized, the oldest of them are dropped: registering needs no account.
func (db *DB) CreateOAuthClient(ctx context.Context, c OAuthClient, maxUnused int) error {
	if _, err := db.conn.ExecContext(ctx,
		`INSERT INTO oauth_clients (client_id, client_name, redirect_uris, created_at) VALUES ($1, $2, $3, $4)`,
		c.ID, c.Name, pq.Array(c.RedirectURIs), c.CreatedAt); err != nil {
		return err
	}
	_, err := db.conn.ExecContext(ctx, `
		DELETE FROM oauth_clients WHERE client_id IN (
			SELECT client_id FROM oauth_clients c
			WHERE NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.client_id)
			  AND NOT EXISTS (SELECT 1 FROM oauth_auth_requests r WHERE r.client_id = c.client_id)
			ORDER BY created_at DESC OFFSET $1)`, maxUnused)
	return err
}

// GetOAuthClient returns a registered client, or sql.ErrNoRows.
func (db *DB) GetOAuthClient(ctx context.Context, id string) (*OAuthClient, error) {
	var c OAuthClient
	if err := db.conn.QueryRowContext(ctx,
		`SELECT client_id, client_name, redirect_uris, created_at FROM oauth_clients WHERE client_id = $1`, id).
		Scan(&c.ID, &c.Name, pq.Array(&c.RedirectURIs), &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (db *DB) CreateOAuthAuthRequest(ctx context.Context, r OAuthAuthRequest) error {
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO oauth_auth_requests
			(id, client_id, client_name, redirect_uri, state, code_challenge, scope, resource, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		r.ID, r.ClientID, r.ClientName, r.RedirectURI, r.State, r.CodeChallenge, r.Scope, r.Resource, r.CreatedAt, r.ExpiresAt)
	return err
}

// GetPendingOAuthAuthRequest returns a request still waiting for a decision,
// or sql.ErrNoRows.
func (db *DB) GetPendingOAuthAuthRequest(ctx context.Context, id string, now time.Time) (*OAuthAuthRequest, error) {
	var r OAuthAuthRequest
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, client_id, client_name, redirect_uri, state, code_challenge, scope, resource, created_at, expires_at
		FROM oauth_auth_requests WHERE id = $1 AND decided_at IS NULL AND expires_at > $2`, id, now).
		Scan(&r.ID, &r.ClientID, &r.ClientName, &r.RedirectURI, &r.State, &r.CodeChallenge, &r.Scope, &r.Resource, &r.CreatedAt, &r.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// DecideOAuthAuthRequest closes a pending request, with its code when it is
// approved and nil when it is denied. scope is what was accepted of it. Only the
// first decision counts.
func (db *DB) DecideOAuthAuthRequest(ctx context.Context, id string, userID int64, scope string, code *OAuthSecret, now time.Time) (bool, error) {
	var prefix, hash sql.NullString
	var expires sql.NullTime
	if code != nil {
		prefix = sql.NullString{String: code.Prefix, Valid: true}
		hash = sql.NullString{String: code.Hash, Valid: true}
		expires = sql.NullTime{Time: code.ExpiresAt, Valid: true}
	}
	res, err := db.conn.ExecContext(ctx, `
		UPDATE oauth_auth_requests
		SET user_id = $2, decided_at = $3, code_prefix = $4, code_hash = $5, code_expires_at = $6, scope = $7
		WHERE id = $1 AND decided_at IS NULL AND expires_at > $3`, id, userID, now, prefix, hash, expires, scope)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// revokeOAuthGrantTx reports whether the authorization was still active.
func revokeOAuthGrantTx(ctx context.Context, tx *sql.Tx, id, reason string, now time.Time) (bool, error) {
	res, err := tx.ExecContext(ctx,
		`UPDATE oauth_grants SET revoked_at = $2, revoke_reason = $3 WHERE id = $1 AND revoked_at IS NULL`, id, now, reason)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func insertOAuthTokensTx(ctx context.Context, tx *sql.Tx, grantID string, t OAuthTokens, now time.Time) (refreshID int64, err error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO oauth_access_tokens (grant_id, prefix, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		grantID, t.Access.Prefix, t.Access.Hash, now, t.Access.ExpiresAt); err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO oauth_refresh_tokens (grant_id, prefix, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		grantID, t.Refresh.Prefix, t.Refresh.Hash, now, t.Refresh.ExpiresAt).Scan(&refreshID)
	return refreshID, err
}

// OAuthCodeRedemption describes one attempt to exchange a code.
type OAuthCodeRedemption struct {
	Prefix string
	// Matches compares the presented code with the stored hash.
	Matches func(storedHash string) bool
	// Check validates the exchange against the original request. The code is
	// spent whatever it answers.
	Check func(r OAuthAuthRequest) error
	// GrantID and GrantExpiresAt describe the authorization to create.
	GrantID        string
	GrantExpiresAt time.Time
	RedirectHost   func(redirectURI string) string
	Tokens         OAuthTokens
	Now            time.Time
}

// RedeemOAuthCode exchanges a code for tokens, once. The row lock makes a
// simultaneous second exchange wait, then find the code already used. On
// ErrOAuthReuse the returned record, when not nil, is the authorization that
// was revoked.
func (db *DB) RedeemOAuthCode(ctx context.Context, p OAuthCodeRedemption) (*OAuthGrantRecord, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var r OAuthAuthRequest
	var hash string
	var expires time.Time
	var userID int64
	var username string
	var allowed bool
	var redeemed sql.NullTime
	var grantID sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT r.id, r.client_id, r.client_name, r.redirect_uri, r.code_challenge, r.scope, r.resource,
		       r.code_hash, r.code_expires_at, r.redeemed_at, r.grant_id, u.id, u.username, u.can_authorize_mcp
		FROM oauth_auth_requests r JOIN users u ON u.id = r.user_id
		WHERE r.code_prefix = $1
		FOR UPDATE OF r FOR SHARE OF u`, p.Prefix).
		Scan(&r.ID, &r.ClientID, &r.ClientName, &r.RedirectURI, &r.CodeChallenge, &r.Scope, &r.Resource,
			&hash, &expires, &redeemed, &grantID, &userID, &username, &allowed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthInvalid
	}
	if err != nil {
		return nil, err
	}
	if !p.Matches(hash) {
		return nil, ErrOAuthInvalid
	}

	g := &OAuthGrantRecord{
		Username: username, UserID: userID, ClientID: r.ClientID, ClientName: r.ClientName,
		Scope: r.Scope, Resource: r.Resource, ExpiresAt: p.GrantExpiresAt,
	}
	if redeemed.Valid {
		if !grantID.Valid {
			return nil, ErrOAuthInvalid // the first attempt was refused: nothing was issued
		}
		g.ID = grantID.String
		cut, err := revokeOAuthGrantTx(ctx, tx, g.ID, OAuthRevokedCodeReplay, p.Now)
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if !cut {
			return nil, ErrOAuthInvalid // already revoked: one alert per incident
		}
		return g, ErrOAuthReuse
	}

	refusal := p.Check(r)
	if refusal == nil && (!expires.After(p.Now) || !allowed) {
		refusal = ErrOAuthInvalid
	}
	if refusal != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE oauth_auth_requests SET redeemed_at = $2 WHERE id = $1`, r.ID, p.Now); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, refusal
	}

	g.ID = p.GrantID
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO oauth_grants (id, user_id, client_id, client_name, redirect_host, scope, resource, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		g.ID, userID, r.ClientID, r.ClientName, p.RedirectHost(r.RedirectURI), r.Scope, r.Resource, p.Now, p.GrantExpiresAt); err != nil {
		return nil, err
	}
	if _, err := insertOAuthTokensTx(ctx, tx, g.ID, p.Tokens, p.Now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE oauth_auth_requests SET redeemed_at = $2, grant_id = $3 WHERE id = $1`, r.ID, p.Now, g.ID); err != nil {
		return nil, err
	}
	return g, tx.Commit()
}

// OAuthRotation describes one use of a refresh token.
type OAuthRotation struct {
	Prefix  string
	Matches func(storedHash string) bool
	// Check validates the request against the authorization, before anything
	// is changed.
	Check func(g OAuthGrantRecord) error
	// Tokens builds the new pair, whose lifetime depends on the authorization.
	Tokens func(g OAuthGrantRecord) OAuthTokens
	// Grace is how long after its use a token is accepted again, provided the
	// one that replaced it has never been used: the answer was lost.
	Grace time.Duration
	Now   time.Time
}

// RotateOAuthRefreshToken replaces a refresh token. The lock on the
// authorization serializes simultaneous refreshes. On ErrOAuthReuse the
// returned authorization has been revoked.
func (db *DB) RotateOAuthRefreshToken(ctx context.Context, p OAuthRotation) (*OAuthGrantRecord, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var g OAuthGrantRecord
	var tokenID int64
	var hash string
	var tokenExpires time.Time
	var usedAt, revokedAt sql.NullTime
	var successor sql.NullInt64
	var allowed bool
	err = tx.QueryRowContext(ctx, `
		SELECT g.id, g.user_id, u.username, u.can_authorize_mcp, g.client_id, g.client_name, g.scope, g.resource,
		       g.expires_at, g.revoked_at, t.id, t.token_hash, t.expires_at, t.used_at, t.successor_id
		FROM oauth_refresh_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id
		JOIN users u ON u.id = g.user_id
		WHERE t.prefix = $1
		FOR UPDATE OF g, t`, p.Prefix).
		Scan(&g.ID, &g.UserID, &g.Username, &allowed, &g.ClientID, &g.ClientName, &g.Scope, &g.Resource,
			&g.ExpiresAt, &revokedAt, &tokenID, &hash, &tokenExpires, &usedAt, &successor)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOAuthInvalid
	}
	if err != nil {
		return nil, err
	}
	if !p.Matches(hash) || revokedAt.Valid || !allowed || !g.ExpiresAt.After(p.Now) || !tokenExpires.After(p.Now) {
		return nil, ErrOAuthInvalid
	}
	if err := p.Check(g); err != nil {
		return nil, err
	}

	if usedAt.Valid {
		lost := false
		if successor.Valid && p.Now.Sub(usedAt.Time) <= p.Grace {
			err := tx.QueryRowContext(ctx,
				`SELECT used_at IS NULL FROM oauth_refresh_tokens WHERE id = $1 FOR UPDATE`, successor.Int64).Scan(&lost)
			if err != nil {
				return nil, err
			}
		}
		if !lost {
			if _, err := revokeOAuthGrantTx(ctx, tx, g.ID, OAuthRevokedTokenReuse, p.Now); err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			return &g, ErrOAuthReuse
		}
	}

	newID, err := insertOAuthTokensTx(ctx, tx, g.ID, p.Tokens(g), p.Now)
	if err != nil {
		return nil, err
	}
	// The lost successor is retired along with the presented token, so only one
	// token of the chain is ever current. The presented token keeps its first
	// use as the start of the grace period.
	if _, err := tx.ExecContext(ctx, `
		UPDATE oauth_refresh_tokens SET used_at = COALESCE(used_at, $3), successor_id = $4
		WHERE id = $1 OR id = $2`, tokenID, successor, p.Now, newID); err != nil {
		return nil, err
	}
	return &g, tx.Commit()
}

// GetOAuthAccessToken resolves an access token of a live authorization whose
// account still holds the right, or returns sql.ErrNoRows.
func (db *DB) GetOAuthAccessToken(ctx context.Context, prefix string, now time.Time) (*OAuthAccessRecord, error) {
	var a OAuthAccessRecord
	err := db.conn.QueryRowContext(ctx, `
		SELECT g.id, g.user_id, u.username, u.role, g.client_id, g.client_name, g.scope, g.resource, g.expires_at,
		       t.token_hash, t.expires_at
		FROM oauth_access_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id
		JOIN users u ON u.id = g.user_id
		WHERE t.prefix = $1 AND t.expires_at > $2 AND g.expires_at > $2 AND g.revoked_at IS NULL AND u.can_authorize_mcp`,
		prefix, now).
		Scan(&a.ID, &a.UserID, &a.Username, &a.Role, &a.ClientID, &a.ClientName, &a.Scope, &a.Resource, &a.ExpiresAt,
			&a.Hash, &a.TokenExpiresAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// TouchOAuthGrant records the last use, at most once a minute.
func (db *DB) TouchOAuthGrant(ctx context.Context, id, ip string, now time.Time) error {
	_, err := db.conn.ExecContext(ctx, `
		UPDATE oauth_grants SET last_used_at = $2, last_used_ip = $3
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < $2::timestamptz - INTERVAL '1 minute')`, id, now, ip)
	return err
}

// ListActiveOAuthGrants lists the authorizations that still open something:
// not revoked, not expired, with a refresh token left to use. An empty
// username lists every account's.
func (db *DB) ListActiveOAuthGrants(ctx context.Context, username string, now time.Time) ([]models.OAuthGrant, error) {
	rows, err := db.conn.QueryContext(ctx, `
		SELECT g.id, u.username, u.role, g.client_name, g.client_id, g.redirect_host, g.scope, g.created_at, g.expires_at,
		       g.last_used_at, g.last_used_ip, MAX(t.expires_at)
		FROM oauth_grants g
		JOIN users u ON u.id = g.user_id
		JOIN oauth_refresh_tokens t ON t.grant_id = g.id AND t.used_at IS NULL AND t.expires_at > $2
		WHERE g.revoked_at IS NULL AND g.expires_at > $2 AND ($1 = '' OR u.username = $1)
		GROUP BY g.id, u.username, u.role
		ORDER BY g.created_at DESC`, username, now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []models.OAuthGrant{}
	for rows.Next() {
		var g models.OAuthGrant
		if err := rows.Scan(&g.ID, &g.Username, &g.HolderRole, &g.ClientName, &g.ClientID, &g.RedirectHost, &g.Scope, &g.CreatedAt,
			&g.ExpiresAt, &g.LastUsedAt, &g.LastUsedIP, &g.IdleExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// RevokeOAuthGrant revokes one authorization, limited to an account unless
// username is empty. It returns the account it belonged to, or sql.ErrNoRows.
func (db *DB) RevokeOAuthGrant(ctx context.Context, id, username, reason string, now time.Time) (owner string, err error) {
	err = db.conn.QueryRowContext(ctx, `
		UPDATE oauth_grants g SET revoked_at = $3, revoke_reason = $4
		FROM users u
		WHERE g.id::text = $1 AND u.id = g.user_id AND ($2 = '' OR u.username = $2) AND g.revoked_at IS NULL
		RETURNING u.username`, id, username, now, reason).Scan(&owner)
	return owner, err
}

// OAuthScopeChange replaces the rights of an authorization.
type OAuthScopeChange struct {
	ID string
	// Seen is the scope the change was decided on; Scope replaces it.
	Seen, Scope string
	// The audit entry written with the change.
	Actor, IP, Details string
	Now                time.Time
}

// UpdateOAuthGrantScope writes the new rights of a live authorization and their
// audit entry together. It returns sql.ErrNoRows when the authorization has
// ended and ErrOAuthScopeChanged when its rights are no longer the ones seen.
func (db *DB) UpdateOAuthGrantScope(ctx context.Context, c OAuthScopeChange) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var stored string
	if err := tx.QueryRowContext(ctx,
		`SELECT scope FROM oauth_grants WHERE id::text = $1 AND revoked_at IS NULL AND expires_at > $2 FOR UPDATE`,
		c.ID, c.Now).Scan(&stored); err != nil {
		return err
	}
	if stored != c.Seen {
		return ErrOAuthScopeChanged
	}
	if _, err := tx.ExecContext(ctx, `UPDATE oauth_grants SET scope = $2 WHERE id::text = $1`, c.ID, c.Scope); err != nil {
		return err
	}
	if _, err := insertAuditLog(ctx, tx, c.Actor, "oauth_grant_rights", "", c.IP, c.Details, "success"); err != nil {
		return err
	}
	return tx.Commit()
}

// RevokeOAuthGrantsForUser revokes every authorization of an account and drops
// the codes it has not exchanged yet.
func (db *DB) RevokeOAuthGrantsForUser(ctx context.Context, username, reason string) (int64, error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n, err := revokeUserOAuthTx(ctx, tx, username, reason)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

func revokeUserOAuthTx(ctx context.Context, tx *sql.Tx, username, reason string) (int64, error) {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM oauth_auth_requests
		WHERE redeemed_at IS NULL AND user_id = (SELECT id FROM users WHERE username = $1)`, username); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE oauth_grants SET revoked_at = now(), revoke_reason = $2
		WHERE revoked_at IS NULL AND user_id = (SELECT id FROM users WHERE username = $1)`, username, reason)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetUserMCPAccess gives or removes the right to authorize a client. Removing
// it revokes the account's authorizations in the same transaction. It returns
// sql.ErrNoRows for an unknown account.
func (db *DB) SetUserMCPAccess(ctx context.Context, userID int64, allowed bool) (username string, revoked int64, err error) {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRowContext(ctx,
		`UPDATE users SET can_authorize_mcp = $2 WHERE id = $1 RETURNING username`, userID, allowed).Scan(&username); err != nil {
		return "", 0, err
	}
	if !allowed {
		if revoked, err = revokeUserOAuthTx(ctx, tx, username, OAuthRevokedRightRemoved); err != nil {
			return "", 0, err
		}
	}
	return username, revoked, tx.Commit()
}

// ClaimExpiringOAuthGrants returns the live authorizations ending before the
// given time that were not reported yet, and marks them as reported.
func (db *DB) ClaimExpiringOAuthGrants(ctx context.Context, before, now time.Time) ([]models.OAuthGrant, error) {
	rows, err := db.conn.QueryContext(ctx, `
		UPDATE oauth_grants g SET expiry_notified_at = $2
		FROM users u
		WHERE u.id = g.user_id AND g.revoked_at IS NULL AND g.expiry_notified_at IS NULL
		  AND g.expires_at > $2 AND g.expires_at <= $1
		  AND EXISTS (SELECT 1 FROM oauth_refresh_tokens t WHERE t.grant_id = g.id AND t.used_at IS NULL AND t.expires_at > $2)
		RETURNING g.id, u.username, g.client_name, g.expires_at`, before, now)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.OAuthGrant
	for rows.Next() {
		var g models.OAuthGrant
		if err := rows.Scan(&g.ID, &g.Username, &g.ClientName, &g.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// CleanOAuth deletes what can no longer be used: requests and access tokens a
// day after they expire, refresh tokens once expired, and authorizations 90
// days after their end.
func (db *DB) CleanOAuth(ctx context.Context, now time.Time) error {
	for _, q := range []string{
		`DELETE FROM oauth_auth_requests WHERE expires_at < $1::timestamptz - INTERVAL '1 day'`,
		`DELETE FROM oauth_access_tokens WHERE expires_at < $1::timestamptz - INTERVAL '1 day'`,
		`DELETE FROM oauth_refresh_tokens WHERE expires_at < $1::timestamptz`,
		// A client keeps its registration while an authorization, even ended, names it.
		`DELETE FROM oauth_clients c WHERE created_at < $1::timestamptz - INTERVAL '30 days'
			AND NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.client_id)
			AND NOT EXISTS (SELECT 1 FROM oauth_auth_requests r WHERE r.client_id = c.client_id)`,
		`DELETE FROM oauth_grants WHERE LEAST(expires_at, COALESCE(revoked_at, expires_at)) < $1::timestamptz - INTERVAL '90 days'`,
	} {
		if _, err := db.conn.ExecContext(ctx, q, now); err != nil {
			return err
		}
	}
	return nil
}
