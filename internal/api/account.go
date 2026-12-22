package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/auth"
	"github.com/saeedafri/sms-be/internal/platform/telemetry"
	"github.com/saeedafri/sms-be/internal/store"

	gen "github.com/saeedafri/sms-be/internal/gen/api"
)

const (
	emailVerificationLifetime = 24 * time.Hour
	passwordResetLifetime     = time.Hour
)

// deliverToken emails the link. The token itself is logged only when no mail
// provider is configured — local development and the test suite, where the log
// is the only way to follow the link. With real mail the log shows that a token
// was issued and never the token: logs are kept and read by whoever runs the
// server, and a reset token there would let anyone with log access take over any account.
//
// The token is deliberately NOT returned in the response, even behind a
// development flag. These endpoints answer 204 by contract, and a reset token
// in an API response would let anyone who knows an email address take the
// account over — exactly the attack this flow exists to prevent. A flag that
// dangerous is not worth the local convenience when a log line does the same
// job, which is why the log line stays even now that mail really goes out.
//
// A send failure is logged, never returned. The token is already stored and
// valid, so the caller's request genuinely succeeded; failing it would tell
// somebody their password reset did not work while a working link sat in the
// database. It would also turn a Resend outage into a broken sign-up flow.
//
// The context is deliberately NOT the request's. These run inline in handlers
// that answer 204 immediately, and on the password-reset path the handler
// returns the same 204 whether or not the address exists — so cancellation
// when the client hangs up would silently drop the mail.
func (s *Server) deliverToken(kind, email, token string) {
	if s.Logger != nil {
		if s.Mail.Enabled() {
			s.Logger.Info("account token issued", "kind", kind, "email", email)
		} else {
			// The one path a link has without mail. The key keeps it out of
			// ClickHouse and in stdout only (telemetry.MailFallbackTokenKey).
			s.Logger.Info("account token issued", "kind", kind, "email", email,
				telemetry.MailFallbackTokenKey, token)
		}
	}
	subject, html, ok := accountEmail(kind, s.appBaseURL(), token)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 15*time.Second)
	defer cancel()
	if err := s.Mail.Send(ctx, email, subject, html); err != nil && s.Logger != nil {
		s.Logger.Error("account email failed", "kind", kind, "email", email, "error", err)
	}
}

// appBaseURL falls back to the frontend's development origin so a deployment
// that forgets to set it still produces a usable link locally rather than one
// beginning "/verify-email", which no mail client can follow.
func (s *Server) appBaseURL() string {
	if s.AppBaseURL != "" {
		return strings.TrimRight(s.AppBaseURL, "/")
	}
	return "http://localhost:3000"
}

// sendVerificationEmail mints a verification token for one user and mails the
// link. Shared by signup and the resend endpoint so the two cannot drift —
// notably over which addresses get the fixed dev token.
func (s *Server) sendVerificationEmail(ctx context.Context, userID uuid.UUID, email string) error {
	if !s.allowAccountEmail(ctx, "verify", email) {
		s.Logger.Warn("verification email skipped: hourly cap reached", "email", email)
		return nil
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if s.EnableDevEndpoints && isFixtureAddress(email) {
		raw = devEmailVerificationToken
		hash = auth.HashToken(raw)
	}
	if err := store.CreateEmailVerification(ctx, s.DB, hash, userID,
		time.Now().Add(emailVerificationLifetime)); err != nil {
		return err
	}
	s.deliverToken("email_verification", email, raw)
	return nil
}

func (s *Server) ResendVerificationEmail(ctx context.Context, _ gen.ResendVerificationEmailRequestObject) (gen.ResendVerificationEmailResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.ResendVerificationEmail401JSONResponse(
			errorBody(codeUnauthenticated, "Missing or invalid bearer token")), nil
	}
	if err := s.sendVerificationEmail(ctx, identity.UserID, identity.Email); err != nil {
		return nil, err
	}
	return gen.ResendVerificationEmail204Response{}, nil
}

func (s *Server) ConfirmVerificationEmail(ctx context.Context, request gen.ConfirmVerificationEmailRequestObject) (gen.ConfirmVerificationEmailResponseObject, error) {
	token := strings.TrimSpace(request.Body.Token)
	if token == "" {
		return gen.ConfirmVerificationEmail422JSONResponse(
			errorBody(codeValidation, "A token is required.")), nil
	}
	err := store.ConsumeEmailVerification(ctx, s.DB, auth.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		// One response for expired, already-used and never-existed. Telling
		// them apart would confirm which tokens were once real.
		return gen.ConfirmVerificationEmail400JSONResponse(errorBody("invalid_token",
			"That link is invalid or has expired. Request a new one.")), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.ConfirmVerificationEmail204Response{}, nil
}

// devEmailVerificationToken is the email-verification token issued when dev
// endpoints are on, for a fixture address. See devPasswordResetToken.
const devEmailVerificationToken = "dev-verify-token"

// reservedTestTLDs are the top-level domains that can never be registered, so
// no real person can ever hold an address under one.
//
// RFC 2606 and RFC 6761 set aside .test, .example, .invalid and .localhost
// permanently for documentation and testing; .internal is reserved for private
// use by RFC 8375. A DNS root that resolves any of them is misconfigured.
var reservedTestTLDs = []string{
	".test", ".example", ".invalid", ".localhost", ".internal",
}

// isFixtureAddress reports whether an address belongs to a test fixture rather
// than a person.
//
// This is what makes the fixed dev tokens below safe to arm. Gating them on
// ENABLE_DEV_ENDPOINTS alone was NOT safe, and was a live account-takeover on
// the public API: /v1/auth/password/reset is an ordinary public endpoint, so
// the nginx rule that denies /v1/dev/* never covered it. Anyone could POST
// /v1/auth/password/forgot for any address, POST the publicly-known
// "dev-reset-token" to /v1/auth/password/reset, and own that account without
// ever seeing its inbox. Verified end to end against the deployment, then
// fixed here.
//
// Two conditions, both required — the same bargain VerifyTOTPWithDevBypass
// makes, and for the same reason. The dev flag alone says "this instance runs
// tests"; it must also be true that the account being acted on IS one of those
// tests. A real address cannot end in a reserved TLD, so a real account can
// never be reached this way however the flag is set.
func isFixtureAddress(email string) bool {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, tld := range reservedTestTLDs {
		if strings.HasSuffix(domain, tld) {
			return true
		}
	}
	return false
}

// devSecretFor says whether an account may be enrolled with the published dev
// TOTP secret: dev endpoints on AND a fixture address, like every other dev
// bypass. The flag alone handed it to real customers.
func (s *Server) devSecretFor(email string) bool {
	return s.EnableDevEndpoints && isFixtureAddress(email)
}

// devCodeFor says whether this caller may be issued the published dev OTP:
// dev endpoints on AND the fixture tenant, the same two conditions every other
// dev bypass makes. The flag alone was not safe here either. Verify is an
// ordinary customer flow on the public API, so an instance running the browser
// suite issued 424242 to every tenant on the box — anyone could pass any
// customer's phone check without ever holding the handset.
//
// The tenant, not the number: an MSISDN has no reserved range the way an
// address has a reserved TLD, and the browser suite signs in as the fixture
// tenant anyway. DevCodeTenant is the demo tenant on a real deployment and the
// zero UUID everywhere else, which no tenant can ever equal — so a customer
// cannot be reached this way however the flag is set.
func (s *Server) devCodeFor(identity store.Identity) bool {
	return s.EnableDevEndpoints && s.DevCodeTenant != uuid.Nil &&
		identity.TenantID == s.DevCodeTenant
}

// devPasswordResetToken is the reset token issued when dev endpoints are on.
// It matches DEV_RESET_TOKEN in ../SMS-UI/src/lib/auth/session-config.ts, which
// is what the dev-only "Open reset link" shortcut on the forgot screen points
// at.
const devPasswordResetToken = "dev-reset-token"

// RequestPasswordReset always answers 204, whether or not the address exists.
// The contract's own description says so: revealing which addresses have
// accounts turns this form into an enumeration oracle.
func (s *Server) RequestPasswordReset(ctx context.Context, request gen.RequestPasswordResetRequestObject) (gen.RequestPasswordResetResponseObject, error) {
	email := strings.ToLower(strings.TrimSpace(string(request.Body.Email)))

	// Capped before the lookup, so the cap behaves the same for addresses that
	// do not exist and the 204 still reveals nothing.
	if !s.allowAccountEmail(ctx, "reset", email) {
		s.Logger.Warn("password reset skipped: hourly cap reached", "email", email)
		return gen.RequestPasswordReset204Response{}, nil
	}
	userID, err := store.FindUserIDByEmail(ctx, s.DB, email)
	if errors.Is(err, store.ErrNotFound) {
		return gen.RequestPasswordReset204Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		return nil, err
	}
	if s.EnableDevEndpoints && isFixtureAddress(email) {
		// A fixed token for a FIXTURE address when dev endpoints are on, so an
		// automated test can follow the reset link without reading an inbox it
		// has no access to.
		//
		// The isFixtureAddress half is not optional: without it this is an
		// unauthenticated account takeover on any address the server knows.
		// See its doc comment.
		//
		// This is the same narrow bargain as auth.DevTOTPSecret, and it is safe
		// for the same reason plus one more: the token is still ARMED only by a
		// genuine reset request, and still stored hashed against the one user
		// who made it. Knowing the string does nothing on its own — visiting
		// the reset page with it before anyone has asked for a reset fails
		// exactly as an unknown token does, which is itself a test we run.
		//
		// Unreachable unless ENABLE_DEV_ENDPOINTS is set, which defaults to off
		// and refuses to start on an unrecognised value.
		raw = devPasswordResetToken
		hash = auth.HashToken(raw)
	}
	if err := store.CreatePasswordReset(ctx, s.DB, hash, userID,
		time.Now().Add(passwordResetLifetime)); err != nil {
		return nil, err
	}
	s.deliverToken("password_reset", email, raw)
	return gen.RequestPasswordReset204Response{}, nil
}

func (s *Server) ResetPassword(ctx context.Context, request gen.ResetPasswordRequestObject) (gen.ResetPasswordResponseObject, error) {
	token := strings.TrimSpace(request.Body.Token)
	if token == "" {
		return gen.ResetPassword422JSONResponse(
			errorBody(codeValidation, "A token is required.")), nil
	}
	if len(request.Body.Password) < minPasswordLen {
		return gen.ResetPassword422JSONResponse(
			errorBody(codeValidation, "Password must be at least 8 characters.")), nil
	}
	hash, err := auth.HashPasswordContext(ctx, request.Body.Password)
	if err != nil {
		return nil, err
	}
	userID, err := store.ConsumePasswordReset(ctx, s.DB, auth.HashToken(token), hash)
	if errors.Is(err, store.ErrNotFound) {
		return gen.ResetPassword422JSONResponse(errorBody(codeValidation,
			"That reset link is invalid or has expired. Request a new one.")), nil
	}
	if err != nil {
		return nil, err
	}
	s.recordAccess(ctx, store.AccessEvent{Event: "password.reset", ActorKind: "user", ActorID: &userID})
	return gen.ResetPassword204Response{}, nil
}

func (s *Server) ChangePassword(ctx context.Context, request gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.ChangePassword401JSONResponse(
			errorBody(codeUnauthenticated, "Missing or invalid bearer token")), nil
	}
	if len(request.Body.NewPassword) < minPasswordLen {
		return gen.ChangePassword422JSONResponse(
			errorBody(codeValidation, "Password must be at least 8 characters.")), nil
	}
	credentials, err := store.LoadUserForMfa(ctx, s.DB, identity.UserID)
	if err != nil {
		return nil, err
	}
	// Requiring the current password is what stops a stolen session from
	// becoming permanent account takeover.
	matched, err := auth.VerifyPasswordContext(ctx, credentials.PasswordHash, request.Body.CurrentPassword)
	if err != nil {
		return nil, err
	}
	if !matched {
		// 401, not 403. The contract assigns each a distinct meaning here —
		// 401 "current password is incorrect", 403 "member role has no access
		// to settings" — and the screen renders them differently: 401 marks the
		// current-password field, 403 is a whole-form refusal. Answering 403
		// for a wrong password put a permissions error on a screen the user has
		// every right to be on, and left the field they actually mistyped
		// unmarked.
		return gen.ChangePassword401JSONResponse(
			errorBody(codeUnauthenticated, "Your current password is incorrect.")), nil
	}
	hash, err := auth.HashPasswordContext(ctx, request.Body.NewPassword)
	if err != nil {
		return nil, err
	}
	if err := store.SetPassword(ctx, s.DB, identity.UserID, hash); err != nil {
		return nil, err
	}
	s.recordAccess(ctx, store.AccessEvent{Event: "password.changed", ActorKind: "user",
		ActorID: &identity.UserID, ActorEmail: identity.Email, TenantID: &identity.TenantID})
	return gen.ChangePassword204Response{}, nil
}

func (s *Server) EnrollMfa(ctx context.Context, _ gen.EnrollMfaRequestObject) (gen.EnrollMfaResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		// This operation declares only a 200 in the contract, so an
		// unauthenticated call surfaces through the generic error path rather
		// than a typed response.
		return nil, errUnauthenticated
	}
	secret, otpauthURI, err := auth.NewTOTPSecret(identity.Email, s.devSecretFor(identity.Email))
	if err != nil {
		return nil, err
	}
	qrSVG, err := auth.QRCodeSVG(otpauthURI)
	if err != nil {
		return nil, err
	}
	// Staged, not enabled: MFA turns on only once a code proves the user
	// actually scanned this. Enabling here would lock out anyone who abandoned
	// the flow halfway.
	sealed, err := store.SealMfaSecret(s.Secrets, secret)
	if err != nil {
		return nil, err
	}
	if err := store.StageMfaSecret(ctx, s.DB, identity.UserID, sealed); errors.Is(err, store.ErrMfaAlreadyEnabled) {
		return mfaAlreadyEnabled{}, nil
	} else if err != nil {
		return nil, err
	}
	return gen.EnrollMfa200JSONResponse(gen.MfaEnrollment{
		Secret: secret, OtpauthUri: otpauthURI, QrSvg: qrSVG,
	}), nil
}

func (s *Server) ConfirmMfaEnrollment(ctx context.Context, request gen.ConfirmMfaEnrollmentRequestObject) (gen.ConfirmMfaEnrollmentResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.ConfirmMfaEnrollment401JSONResponse(
			errorBody(codeUnauthenticated, "Missing or invalid bearer token")), nil
	}
	credentials, err := store.LoadUserForMfa(ctx, s.DB, identity.UserID)
	if err != nil {
		return nil, err
	}
	if credentials.MFAEnabled {
		return gen.ConfirmMfaEnrollment409JSONResponse(
			errorBody(codeConflict, "Two-factor authentication is already enabled.")), nil
	}
	if credentials.MFASecret == "" {
		return gen.ConfirmMfaEnrollment409JSONResponse(
			errorBody(codeConflict, "Start enrolment before confirming it.")), nil
	}
	secret, err := store.OpenMfaSecret(s.Secrets, credentials.MFASecret)
	if err != nil {
		return nil, err
	}
	if !auth.VerifyTOTPWithDevBypass(secret, request.Body.Code, s.EnableDevEndpoints) {
		return gen.ConfirmMfaEnrollment401JSONResponse(
			errorBody(codeUnauthenticated, "That code is not valid. Try the current one.")), nil
	}
	codes, hashes, err := auth.NewRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := store.EnableMfa(ctx, s.DB, identity.UserID, hashes); err != nil {
		return nil, err
	}
	// Recorded on confirmation, not on EnrollMfa: enrolment is staged until a
	// code proves the user scanned it, and someone who opened the screen and
	// walked away has not turned anything on.
	s.recordActivity(ctx, identity, store.ActivityMFAEnroll,
		"Enabled two-factor authentication")
	// These are shown once and never again — only their hashes are stored.
	return gen.ConfirmMfaEnrollment200JSONResponse(gen.MfaRecoveryCodes{
		RecoveryCodes: codes,
	}), nil
}

func (s *Server) DisableMfa(ctx context.Context, request gen.DisableMfaRequestObject) (gen.DisableMfaResponseObject, error) {
	identity, ok := identityFrom(ctx)
	if !ok {
		return gen.DisableMfa401JSONResponse(
			errorBody(codeUnauthenticated, "Missing or invalid bearer token")), nil
	}
	credentials, err := store.LoadUserForMfa(ctx, s.DB, identity.UserID)
	if err != nil {
		return nil, err
	}
	if !credentials.MFAEnabled {
		return gen.DisableMfa204Response{}, nil
	}
	// Turning MFA off is exactly what an attacker holding a stolen session
	// would try first, so it costs a current code.
	secret, err := store.OpenMfaSecret(s.Secrets, credentials.MFASecret)
	if err != nil {
		return nil, err
	}
	if !auth.VerifyTOTPWithDevBypass(secret, request.Body.Code, s.EnableDevEndpoints) {
		return gen.DisableMfa401JSONResponse(
			errorBody(codeUnauthenticated, "That code is not valid.")), nil
	}
	if err := store.DisableMfa(ctx, s.DB, identity.UserID); err != nil {
		return nil, err
	}
	s.recordActivity(ctx, identity, store.ActivityMFADisable,
		"Disabled two-factor authentication")
	return gen.DisableMfa204Response{}, nil
}

// VerifyMfaChallenge completes the login that Login deliberately withheld a
// session from.
func (s *Server) VerifyMfaChallenge(ctx context.Context, request gen.VerifyMfaChallengeRequestObject) (gen.VerifyMfaChallengeResponseObject, error) {
	challengeToken := strings.TrimSpace(request.Body.ChallengeToken)
	if challengeToken == "" {
		return gen.VerifyMfaChallenge401JSONResponse(
			errorBody(codeUnauthenticated, "That challenge is not valid.")), nil
	}

	userID, err := store.ConsumeMfaChallenge(ctx, s.DB, auth.HashToken(challengeToken))
	if errors.Is(err, store.ErrNotFound) {
		// 410 Gone rather than 401: the contract distinguishes an expired or
		// spent challenge from a wrong code, and the UI sends the user back to
		// the login form for the former.
		return gen.VerifyMfaChallenge410JSONResponse(errorBody("challenge_expired",
			"That sign-in attempt has expired. Start again.")), nil
	}
	if err != nil {
		return nil, err
	}

	credentials, err := store.LoadUserForMfa(ctx, s.DB, userID)
	if err != nil {
		return nil, err
	}

	verified := false
	switch request.Body.Method {
	case "recovery_code":
		codeHash := auth.HashToken(auth.NormaliseRecoveryCode(request.Body.Code))
		err := store.ConsumeRecoveryCode(ctx, s.DB, userID, codeHash)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		verified = err == nil
	default:
		secret, err := store.OpenMfaSecret(s.Secrets, credentials.MFASecret)
		if err != nil {
			return nil, err
		}
		verified = auth.VerifyTOTPWithDevBypass(secret, request.Body.Code, s.EnableDevEndpoints)
	}
	if !verified {
		s.recordAccess(ctx, store.AccessEvent{Event: "mfa.failed", ActorKind: "user", ActorID: &userID,
			Detail: string(request.Body.Method)})
		return gen.VerifyMfaChallenge401JSONResponse(
			errorBody(codeUnauthenticated, "That code is not valid.")), nil
	}

	membership, err := store.FindMembership(ctx, s.DB, userID)
	if err != nil {
		return nil, err
	}
	session, err := s.issueSession(ctx, membership.TenantID, userID)
	if err != nil {
		return nil, err
	}
	return gen.VerifyMfaChallenge200JSONResponse(session), nil
}
