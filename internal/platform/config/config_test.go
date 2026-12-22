package config

import (
	"testing"
	"time"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/sms_test")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("JWT_SIGNING_KEY", "test")
}

func TestLoadRejectsMissingRequiredValue(t *testing.T) {
	setValidEnv(t)
	t.Setenv("DATABASE_URL", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected an error when DATABASE_URL is unset, got nil")
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	setValidEnv(t)
	t.Setenv("CONTROL_API_ADDR", "")
	t.Setenv("LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned an unexpected error: %v", err)
	}
	if cfg.ControlAPIAddr != ":8080" {
		t.Fatalf("ControlAPIAddr = %q, want %q", cfg.ControlAPIAddr, ":8080")
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want %q", cfg.LogLevel, "info")
	}
}

// ClickHouse arrives in Stage 5. Until then its absence must not stop the
// process from starting.
func TestLoadDoesNotRequireClickHouse(t *testing.T) {
	setValidEnv(t)
	t.Setenv("CLICKHOUSE_URL", "")

	if _, err := Load(); err != nil {
		t.Fatalf("Load should tolerate an unset CLICKHOUSE_URL, got: %v", err)
	}
}

// RCS carrier credentials. Half a credential set is the failure worth catching
// at boot: it builds a carrier that refuses every call, and the endpoint then
// reports "no RCS carrier configured" on a deployment whose operator has just
// finished configuring one.

func setAirtelEnv(t *testing.T) {
	t.Helper()
	t.Setenv("RCS_AIRTEL_BASE_URL", "https://iqconversation.airtel.in/gateway/airtel-xchange")
	t.Setenv("RCS_AIRTEL_AUTH_TOKEN", "dGVzdDp0ZXN0")
	// Airtel's account identifiers. Capability discovery does not need them,
	// but template registration and send both refuse without them, so a
	// deployment missing them can check reachability and never send.
	t.Setenv("RCS_AIRTEL_CUSTOMER_ID", "Profile_1")
	t.Setenv("RCS_AIRTEL_SUBACCOUNT_ID", "f5cb2399-0000-479c-0000-f11a3d710000")
}

func setViEnv(t *testing.T) {
	t.Helper()
	t.Setenv("RCS_VI_BASE_URL", "https://api.virbm.in")
	t.Setenv("RCS_VI_TOKEN_URL", "https://auth.virbm.in/auth/oauth/token")
	t.Setenv("RCS_VI_CLIENT_ID", "cid")
	t.Setenv("RCS_VI_CLIENT_SECRET", "secret")
}

func TestNoRCSCredentialsIsAValidDeployment(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v — a deployment without an RCS agreement must still start", err)
	}
	if cfg.RCSCarrierName() != "" {
		t.Errorf("RCSCarrierName = %q, want empty", cfg.RCSCarrierName())
	}
}

func TestASingleCarriersCredentialsSelectItWithoutBeingNamed(t *testing.T) {
	setValidEnv(t)
	setAirtelEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RCSCarrierName() != "airtel" {
		t.Errorf("RCSCarrierName = %q, want airtel", cfg.RCSCarrierName())
	}
}

func TestHalfConfiguredCarrierRefusesToStart(t *testing.T) {
	setValidEnv(t)
	setAirtelEnv(t)
	t.Setenv("RCS_AIRTEL_CUSTOMER_ID", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load accepted Airtel credentials with no customer id")
	}
	// The message has to name the field. "RCS misconfigured" sends someone
	// reading three env files instead of one line.
	if !contains(err.Error(), "RCS_AIRTEL_CUSTOMER_ID") {
		t.Errorf("error = %q, want it to name the missing field", err)
	}
}

// The two carriers give different answers for the same handset, so choosing
// between them silently would make the product's answer depend on the order of
// fields in this package.
func TestBothCarriersConfiguredRequiresSayingWhichOne(t *testing.T) {
	setValidEnv(t)
	setAirtelEnv(t)
	setViEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("Load picked a carrier on its own when both were configured")
	}

	t.Setenv("RCS_VENDOR", "vi")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RCSCarrierName() != "vi" {
		t.Errorf("RCSCarrierName = %q, want vi", cfg.RCSCarrierName())
	}
}

func TestAnUnknownVendorNameRefusesToStart(t *testing.T) {
	setValidEnv(t)
	setAirtelEnv(t)
	t.Setenv("RCS_VENDOR", "jio")

	if _, err := Load(); err == nil {
		t.Fatal("Load accepted a carrier this build has no client for")
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// The account identifiers arrived with the send path, after capability
// discovery had already shipped needing only three fields. A deployment left on
// the old three would answer reachability questions and refuse every send, with
// nothing at boot saying why.
func TestAirtelWithoutItsAccountIdentifiersRefusesToStart(t *testing.T) {
	setValidEnv(t)
	setAirtelEnv(t)
	t.Setenv("RCS_AIRTEL_CUSTOMER_ID", "")
	t.Setenv("RCS_AIRTEL_SUBACCOUNT_ID", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Airtel started with no customer or sub-account id")
	}
	for _, field := range []string{"RCS_AIRTEL_CUSTOMER_ID", "RCS_AIRTEL_SUBACCOUNT_ID"} {
		if !contains(err.Error(), field) {
			t.Errorf("error = %q, want it to name %s", err, field)
		}
	}
}

// A typo that trusted nobody would break every allowlist; one that trusted
// everybody would reopen the spoofed-address hole. Either way, refuse to start.
func TestAMalformedTrustedProxyListStopsTheServer(t *testing.T) {
	setValidEnv(t)
	t.Setenv("TRUSTED_PROXY_CIDRS", "not-a-cidr")
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted TRUSTED_PROXY_CIDRS=not-a-cidr")
	}
}

// A guessable dashboard token would let anyone choose their own address.
func TestAShortBFFTokenStopsTheServer(t *testing.T) {
	setValidEnv(t)
	t.Setenv("BFF_CLIENT_IP_TOKEN", "short")
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted a 5-byte BFF_CLIENT_IP_TOKEN")
	}
	t.Setenv("BFF_CLIENT_IP_TOKEN", "0123456789abcdef0123456789abcdef")
	if cfg, err := Load(); err != nil || cfg.BFFClientIPToken == "" {
		t.Fatalf("Load refused a 32-byte token: %v", err)
	}
}

// The abuse limits default on, and a typo in them stops the server rather than
// silently switching protection off.
func TestAbuseLimitsDefaultOnAndRefuseNonsense(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil || cfg.AbuseIPPerMinute != 1200 || cfg.AbuseTokenPerMinute != 6000 {
		t.Fatalf("defaults = %d/%d (%v), want 1200/6000", cfg.AbuseIPPerMinute, cfg.AbuseTokenPerMinute, err)
	}
	for name, value := range map[string]string{
		"ABUSE_IP_PER_MINUTE": "lots", "ABUSE_TOKEN_PER_MINUTE": "-1", "ABUSE_IGNORE_CIDRS": "not-a-cidr",
	} {
		t.Run(name, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv(name, value)
			if _, err := Load(); err == nil {
				t.Fatalf("Load accepted %s=%s", name, value)
			}
		})
	}
}

// DND_MODE defaults to deny, which refuses Indian promotional SMS, and a mode
// this build does not know stops the server rather than silently checking
// nothing.
func TestDNDModeDefaultsToDenyAndRefusesAnUnknownMode(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil || cfg.DNDMode != "deny" {
		t.Fatalf("default = %q (%v), want deny", cfg.DNDMode, err)
	}
	t.Setenv("DND_MODE", "operator")
	if cfg, err := Load(); err != nil || cfg.DNDMode != "operator" {
		t.Fatalf("operator = %q (%v)", cfg.DNDMode, err)
	}
	t.Setenv("DND_MODE", "some-provider")
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted DND_MODE=some-provider")
	}
}

func TestApprovedLinksAreOnForIndiaUnlessSwitchedOff(t *testing.T) {
	setValidEnv(t)
	if cfg, _ := Load(); !cfg.ApprovedLinkCountries["IN"] || len(cfg.ApprovedLinkCountries) != 1 {
		t.Fatalf("default = %v, want India only", cfg.ApprovedLinkCountries)
	}
	t.Setenv("APPROVED_LINK_COUNTRIES", "none")
	if cfg, _ := Load(); len(cfg.ApprovedLinkCountries) != 0 {
		t.Fatalf("none = %v, want the rule off", cfg.ApprovedLinkCountries)
	}
}

func TestDevEndpointsRefuseToStartInProduction(t *testing.T) {
	setValidEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("ENABLE_DEV_ENDPOINTS", "true")
	if _, err := Load(); err == nil {
		t.Fatal("started with dev endpoints on in production")
	}

	t.Setenv("ENABLE_DEV_ENDPOINTS", "false")
	if _, err := Load(); err != nil {
		t.Fatalf("production without dev endpoints refused to start: %v", err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("ENABLE_DEV_ENDPOINTS", "true")
	if _, err := Load(); err != nil {
		t.Fatalf("a test box with dev endpoints refused to start: %v", err)
	}
}

// Defaults: a 100 ms ClickHouse write linger, and every request logged.
func TestWriteVolumeDefaults(t *testing.T) {
	setValidEnv(t)
	t.Setenv("CLICKHOUSE_WRITE_LINGER", "")
	t.Setenv("REQUEST_LOG_SUCCESS_SAMPLE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ClickHouseWriteLinger != 100*time.Millisecond {
		t.Errorf("ClickHouseWriteLinger = %v, want 100ms", cfg.ClickHouseWriteLinger)
	}
	if cfg.RequestLogSuccessSample != 1 {
		t.Errorf("RequestLogSuccessSample = %d, want 1 (log every request)", cfg.RequestLogSuccessSample)
	}
}

func TestWriteVolumeSettingsAreRead(t *testing.T) {
	setValidEnv(t)
	t.Setenv("CLICKHOUSE_WRITE_LINGER", "0")
	t.Setenv("REQUEST_LOG_SUCCESS_SAMPLE", "100")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ClickHouseWriteLinger != 0 || cfg.RequestLogSuccessSample != 100 {
		t.Fatalf("linger %v, sample %d; want 0 and 100", cfg.ClickHouseWriteLinger, cfg.RequestLogSuccessSample)
	}
	t.Setenv("CLICKHOUSE_WRITE_LINGER", "250ms")
	if cfg, err = Load(); err != nil || cfg.ClickHouseWriteLinger != 250*time.Millisecond {
		t.Fatalf("CLICKHOUSE_WRITE_LINGER=250ms gave %v, %v", cfg.ClickHouseWriteLinger, err)
	}
}

// A bad value stops the process rather than running with a guess.
func TestWriteVolumeSettingsRefuseNonsense(t *testing.T) {
	for name, value := range map[string]string{
		"CLICKHOUSE_WRITE_LINGER":    "100", // no unit
		"REQUEST_LOG_SUCCESS_SAMPLE": "0",   // keeps nothing
	} {
		t.Run(name+"="+value, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv(name, value)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%q was accepted", name, value)
			}
		})
	}
	for _, value := range []string{"-1ms", "2s", "soon"} {
		setValidEnv(t)
		t.Setenv("CLICKHOUSE_WRITE_LINGER", value)
		if _, err := Load(); err == nil {
			t.Fatalf("CLICKHOUSE_WRITE_LINGER=%q was accepted", value)
		}
	}
}
