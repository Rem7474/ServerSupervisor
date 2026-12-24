package authn

import (
	"context"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/auth"
	"github.com/serversupervisor/server/internal/models"
)

// Second factor asked again of an account that is already signed in, before a
// sensitive action. The password is not asked: the session proves it, or the
// account signs in through SSO and has none.

// SecondFactors reports which second factors the account has registered.
func (s *Service) SecondFactors(ctx context.Context, user *models.User) models.MFARequirement {
	return models.MFARequirement{
		TOTP:     user.MFAEnabled && user.TOTPSecret != "",
		WebAuthn: s.wa != nil && s.HasWebAuthnCredentials(ctx, user.ID),
	}
}

func invalidSecondFactor() error {
	return apperr.Validation("invalid verification code").I18n(apperr.CodeSecondFactorInvalid, nil)
}

func tooManyAttempts() error {
	return apperr.TooManyRequests("too many failed attempts, try again later").I18n(apperr.CodeSecondFactorBlocked, nil)
}

// VerifySecondFactor checks a TOTP or backup code. Failures count toward the
// same per-address limit as failed logins. The refusal is not a 401, which
// would sign the account out of the web interface.
func (s *Service) VerifySecondFactor(ctx context.Context, username, code, ip, userAgent string) error {
	if s.ipBlocked(ctx, ip) {
		return tooManyAttempts()
	}
	user, err := s.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return apperr.Unauthorized("unauthorized")
	}
	if !user.MFAEnabled || user.TOTPSecret == "" || code == "" {
		return invalidSecondFactor()
	}
	if auth.VerifyTOTPCode(user.TOTPSecret, code) {
		return nil
	}
	// A backup code that cannot be marked as used is refused.
	if !auth.VerifyBackupCode(user.BackupCodes, code) || s.repo.ConsumeMFABackupCode(ctx, username, code) != nil {
		s.recordFailure(ctx, username, ip, userAgent)
		return invalidSecondFactor()
	}
	return nil
}

// BeginSecondFactorWebAuthn starts a security-key check, completed by
// FinishSecondFactorWebAuthn.
func (s *Service) BeginSecondFactorWebAuthn(ctx context.Context, username, ip string) (*protocol.CredentialAssertion, string, error) {
	if err := s.requireWebAuthn(); err != nil {
		return nil, "", err
	}
	if s.ipBlocked(ctx, ip) {
		return nil, "", tooManyAttempts()
	}
	user, err := s.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, "", apperr.Unauthorized("unauthorized")
	}
	creds, err := s.repo.ListWebAuthnCredentials(ctx, user.ID)
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	if len(creds) == 0 {
		return nil, "", invalidSecondFactor()
	}
	assertion, session, err := s.wa.BeginLogin(newWebauthnUser(user.ID, user.Username, creds),
		webauthn.WithUserVerification(protocol.VerificationPreferred))
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	token, err := s.webauthnSessions.put(*session)
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	return assertion, token, nil
}

// FinishSecondFactorWebAuthn checks the answer of a security key.
func (s *Service) FinishSecondFactorWebAuthn(ctx context.Context, username, sessionToken string, answer []byte, ip, userAgent string) error {
	if s.ipBlocked(ctx, ip) {
		return tooManyAttempts()
	}
	_, err := s.FinishWebAuthnLogin(ctx, username, sessionToken, answer, ip, userAgent)
	if e := apperr.From(err); err != nil && e.HTTPStatus == http.StatusUnauthorized {
		return invalidSecondFactor()
	}
	return err
}
