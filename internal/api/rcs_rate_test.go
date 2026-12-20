package api

import (
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/store"
)

func TestAnRCSConnectionsRateIsItsOwnOrItsVendorsDefault(t *testing.T) {
	tps := 300
	for name, tc := range map[string]struct {
		connection store.RCSConnection
		want       int
		burst      int
		window     time.Duration
	}{
		"airtel default": {store.RCSConnection{Vendor: "airtel"}, 40, 0, 0},
		"airtel raised":  {store.RCSConnection{Vendor: "airtel", MaxTPS: &tps}, 300, 0, 0},
		"vi unpublished": {store.RCSConnection{Vendor: "vi"}, 0, 0, 0},
		"vi with burst": {store.RCSConnection{Vendor: "vi", MaxTPS: &tps, BurstPercent: 20,
			BurstWindowSeconds: 30}, 300, 20, 30 * time.Second},
	} {
		got := RCSConnectionRate(tc.connection)
		if got.TPS != tc.want || got.BurstPercent != tc.burst || got.BurstWindow != tc.window {
			t.Errorf("%s: %+v, want %d +%d%% over %v", name, got, tc.want, tc.burst, tc.window)
		}
	}
}
