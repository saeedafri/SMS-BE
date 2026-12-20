package api

import "net/http"

// mfaAlreadyEnabled answers an enrolment while a second factor is on: 409,
// code mfa_already_enabled.
//
// Enrol used to overwrite an enabled factor and switch it off, so a stolen
// session could put its own authenticator and recovery codes in place of the
// real ones (review 2026-12-20, finding 2). Changing authenticators is
// disable, which costs a current code, then enrol.
//
// CONTRACT GAP: neither enrollMfa (200, 403) nor operatorEnrollMfa (200, 401)
// declares a 409 in the frontend contract, so this is a hand-written response
// that satisfies both generated response interfaces. The contract should add
// 409 to both operations; the frontend should treat it as "turn 2FA off
// first".
type mfaAlreadyEnabled struct{}

const mfaAlreadyEnabledMessage = "Two-factor authentication is already on. " +
	"Turn it off with a current code before setting up a new authenticator."

func (mfaAlreadyEnabled) write(w http.ResponseWriter) error {
	writeError(w, http.StatusConflict, "mfa_already_enabled", mfaAlreadyEnabledMessage)
	return nil
}

func (r mfaAlreadyEnabled) VisitEnrollMfaResponse(w http.ResponseWriter) error { return r.write(w) }

func (r mfaAlreadyEnabled) VisitOperatorEnrollMfaResponse(w http.ResponseWriter) error {
	return r.write(w)
}
