package config

import (
	"testing"
	"time"
)

// DPDP Rules r.8(3): a year from 13 May 2027, unless the deployment says
// otherwise.
func TestTheMessageLogLegalFloorDefaultsToOneYearFromTheDPDPDate(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MessageLogLegalMinDays != 365 ||
		!cfg.MessageLogLegalMinFrom.Equal(time.Date(2027, 5, 13, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("floor %d days from %s", cfg.MessageLogLegalMinDays, cfg.MessageLogLegalMinFrom)
	}
}

func TestTheMessageLogLegalFloorIsConfigurable(t *testing.T) {
	setValidEnv(t)
	t.Setenv("MESSAGE_LOG_LEGAL_MIN_DAYS", "0")
	t.Setenv("MESSAGE_LOG_LEGAL_MIN_FROM", "2026-12-20")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MessageLogLegalMinDays != 0 || cfg.MessageLogLegalMinFrom.Day() != 20 {
		t.Fatalf("floor %d days from %s", cfg.MessageLogLegalMinDays, cfg.MessageLogLegalMinFrom)
	}
}

// A floor above the table's 365-day TTL would be a promise the TTL breaks; a
// date that is not a date is a misconfiguration. Both stop the process.
func TestAnUnkeepableOrMalformedLegalFloorStopsTheProcess(t *testing.T) {
	for name, env := range map[string][2]string{
		"above the TTL": {"400", "2027-05-13"},
		"negative":      {"-1", "2027-05-13"},
		"bad date":      {"365", "13/05/2027"},
	} {
		t.Run(name, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("MESSAGE_LOG_LEGAL_MIN_DAYS", env[0])
			t.Setenv("MESSAGE_LOG_LEGAL_MIN_FROM", env[1])
			if _, err := Load(); err == nil {
				t.Fatal("Load accepted it")
			}
		})
	}
}
