package api

import (
	"strings"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/store"
)

func TestBootWarnsOfABindWhoseWindowCannotCarryItsTPS(t *testing.T) {
	connections := []store.Connection{
		{Carrier: "AIRTEL", Label: "default window", Status: "active", BindType: "transceiver", MaxTps: 500, WindowSize: 10},
		{Carrier: "AIRTEL", Label: "sized", Status: "active", BindType: "transceiver", MaxTps: 500, WindowSize: 64},
		{Carrier: "JIO", Label: "disabled", Status: "disabled", BindType: "transceiver", MaxTps: 500, WindowSize: 10},
		{Carrier: "JIO", Label: "receipts only", Status: "active", BindType: "receiver", MaxTps: 500, WindowSize: 1},
	}
	warnings := smppWindowWarnings(connections, 100*time.Millisecond)
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"default window"`) ||
		!strings.Contains(warnings[0], "at most 100/s") || !strings.Contains(warnings[0], "at least 50") {
		t.Fatalf("warnings = %q, want one naming the default-window bind, its 100/s and the 50 it needs", warnings)
	}
}
