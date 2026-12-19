package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// Operator MFA was opt-in, so on a deployment with no OPERATOR_IP_ALLOWLIST a
// password alone was every customer's data. A real operator with no second
// factor can now only enrol one; the same session works once it has.
func TestAnOperatorWithoutASecondFactorCanOnlyEnrolOne(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	// Not a reserved-TLD address, so the browser-suite exemption cannot apply.
	email := "ops-" + uuid.NewString()[:8] + "@relaysms.in"
	token := h.operatorTokenAs(email, "admin")
	t.Cleanup(func() {
		_, _ = h.admin.Exec(context.Background(), `DELETE FROM operator_users WHERE email = $1`, email)
	})

	refused := h.do(http.MethodGet, "/v1/operator/tenants", token, nil)
	if refused.Code != http.StatusForbidden || refused.errorCode(t) != "mfa_enrollment_required" {
		t.Fatalf("unenrolled operator GET tenants = %d %s, want 403 mfa_enrollment_required",
			refused.Code, refused.Body)
	}
	var me struct {
		MfaEnabled bool `json:"mfaEnabled"`
	}
	if res := h.do(http.MethodGet, "/v1/operator/me", token, nil); res.Code != http.StatusOK {
		t.Fatalf("GET me = %d %s, want 200: the console reads it to find the enrol screen", res.Code, res.Body)
	} else if res.decode(t, &me); me.MfaEnabled {
		t.Fatal("me says MFA is on before enrolment")
	}

	var enrolment struct {
		Secret string `json:"secret"`
	}
	enroll := h.do(http.MethodPost, "/v1/operator/mfa/enroll", token, nil)
	if enroll.Code != http.StatusOK {
		t.Fatalf("enroll = %d %s", enroll.Code, enroll.Body)
	}
	enroll.decode(t, &enrolment)
	if res := h.do(http.MethodPost, "/v1/operator/mfa/confirm", token,
		map[string]any{"code": currentTOTP(t, enrolment.Secret)}); res.Code != http.StatusOK {
		t.Fatalf("confirm = %d %s", res.Code, res.Body)
	}
	if res := h.do(http.MethodGet, "/v1/operator/tenants", token, nil); res.Code != http.StatusOK {
		t.Errorf("enrolled operator GET tenants = %d %s, want 200", res.Code, res.Body)
	}
}
