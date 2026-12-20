package store

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/saeedafri/sms-be/internal/platform/secrets"
)

const exampleTOTPSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

func testBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.NewBox(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("m", 32))))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func TestASealedTOTPSecretOpensAndIsNotReadable(t *testing.T) {
	box := testBox(t)
	stored, err := SealMfaSecret(box, exampleTOTPSecret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, sealedMfaPrefix) || strings.Contains(stored, exampleTOTPSecret) {
		t.Fatalf("stored = %q, want a sealed value that does not contain the secret", stored)
	}
	opened, err := OpenMfaSecret(box, stored)
	if err != nil || opened != exampleTOTPSecret {
		t.Fatalf("open = %q, %v", opened, err)
	}
}

// Rows enrolled before sealing keep verifying until the boot step seals them.
func TestAPlaintextTOTPSecretFromBeforeSealingStillOpens(t *testing.T) {
	for _, box := range []*secrets.Box{testBox(t), nil} {
		if opened, err := OpenMfaSecret(box, exampleTOTPSecret); err != nil || opened != exampleTOTPSecret {
			t.Errorf("legacy open = %q, %v", opened, err)
		}
		if opened, err := OpenMfaSecret(box, ""); err != nil || opened != "" {
			t.Errorf("not enrolled = %q, %v", opened, err)
		}
	}
}

func TestWithoutAKeyATOTPSecretIsRefusedNotStoredInTheClear(t *testing.T) {
	if _, err := SealMfaSecret(nil, exampleTOTPSecret); !errors.Is(err, secrets.ErrNoKey) {
		t.Fatalf("seal with no key = %v, want ErrNoKey", err)
	}
	stored, _ := SealMfaSecret(testBox(t), exampleTOTPSecret)
	if _, err := OpenMfaSecret(nil, stored); !errors.Is(err, secrets.ErrNoKey) {
		t.Fatalf("open with no key = %v, want ErrNoKey", err)
	}
}
