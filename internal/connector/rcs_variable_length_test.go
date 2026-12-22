package connector

import (
	"strings"
	"testing"
)

// Airtel's validation error #15: "Variable length cannot be greater than 30
// characters!!" (RCS API v2.1, p.64). Only Airtel documents it.
func TestOnlyAirtelLimitsAVariablesLength(t *testing.T) {
	if got := RCSVariableMaxLength("AIRTEL"); got != 30 {
		t.Fatalf("AIRTEL limit = %d, want 30", got)
	}
	if got := RCSVariableMaxLength("airtel"); got != 30 {
		t.Fatalf("airtel (lower case) limit = %d, want 30", got)
	}
	for _, carrier := range []string{"VI", "JIO", "GOOGLE", "TRUSTSIGNAL", ""} {
		if got := RCSVariableMaxLength(carrier); got != 0 {
			t.Errorf("%q limit = %d, want 0 (no documented limit)", carrier, got)
		}
	}
}

// Counted as Airtel's Java gateway counts a String: UTF-16 code units. Hindi
// letters are one each; an emoji outside the basic plane is two, so a value
// Airtel would refuse is never let through by counting it as one.
func TestAVariablesLengthIsCountedAsAirtelCountsIt(t *testing.T) {
	cases := map[string]int{
		"":                      0,
		strings.Repeat("a", 30): 30,
		"प्रिया":                6,
		"Priya 🎉":               8,
		strings.Repeat("é", 30): 30,
	}
	for value, want := range cases {
		if got := VariableLength(value); got != want {
			t.Errorf("VariableLength(%q) = %d, want %d", value, got, want)
		}
	}
}
