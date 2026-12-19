package api

import (
	"net/http"
)

// codeMfaEnrollmentRequired tells the operator console to send its user to the
// enrolment screen rather than show a permissions error.
const codeMfaEnrollmentRequired = "mfa_enrollment_required"

// operatorMayWithoutMfa is what a signed-in operator with no second factor can
// still reach: who they are (GET /me carries mfaEnabled, which is how the
// console knows where to send them) and the two steps of enrolment.
var operatorMayWithoutMfa = map[string]bool{
	"GET /v1/operator/me":           true,
	"POST /v1/operator/mfa/enroll":  true,
	"POST /v1/operator/mfa/confirm": true,
}

// requireOperatorSecondFactor refuses every other operator call until the
// operator has enrolled a second factor.
//
// Operator MFA was opt-in, and OPERATOR_IP_ALLOWLIST is empty unless someone
// sets it, so on a default deployment one phished or reused password was every
// customer's data. A session is still issued on the password alone (there is
// nothing to challenge yet), but it can do nothing except enrol. Once enrolled,
// login asks for a code like any other.
//
// This is trust on first use: whoever holds the password of an operator who has
// never enrolled can enrol their own authenticator. WarnOnPublishedOperatorPassword
// still reports those accounts at boot for that reason.
//
// The fixture operator on an instance running the browser suite is exempt by
// the same two conditions as every dev bypass (devSecretFor): dev endpoints on,
// which production refuses, and a reserved-TLD address no person can hold.
func (s *Server) requireOperatorSecondFactor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		operator, ok := operatorFrom(r.Context())
		if ok && !operator.MFAEnabled && !operatorMayWithoutMfa[routeKey(r)] &&
			!s.devSecretFor(operator.Email) {
			writeError(w, http.StatusForbidden, codeMfaEnrollmentRequired,
				"Set up two-factor authentication to use the operator console.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
