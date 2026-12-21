package outcomes

import (
	"errors"
	"testing"
)

func TestPackRoundTripsEveryStatusAndTheLargestReason(t *testing.T) {
	for status := Pending; status <= Read; status++ {
		for _, reason := range []uint16{0, 1, 27, MaxReason} {
			o, err := Pack(status, reason)
			if err != nil {
				t.Fatalf("Pack(%d,%d): %v", status, reason, err)
			}
			if o.Status() != status || o.Reason() != reason {
				t.Fatalf("Pack(%d,%d) = %d, unpacks to (%d,%d)", status, reason, o, o.Status(), o.Reason())
			}
		}
	}
}

func TestPackRefusesWhatDoesNotFitInSixteenBits(t *testing.T) {
	if _, err := Pack(16, 0); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("status 16: err = %v, want ErrOutOfRange", err)
	}
	if _, err := Pack(Delivered, MaxReason+1); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("reason %d: err = %v, want ErrOutOfRange", MaxReason+1, err)
	}
}

func TestEveryDeliveredMessageWithoutAReasonIsTheSameValue(t *testing.T) {
	// The whole size argument rests on this: the common case is one constant.
	a, _ := Pack(Delivered, 0)
	b, _ := Pack(Delivered, 0)
	if a != b || a == 0 {
		t.Fatalf("delivered packs to %d and %d", a, b)
	}
}

func TestReasonsStoresEachCodeOnceAndKeepsIdsStable(t *testing.T) {
	r, err := NewReasons([]string{"smpp_receipt:UNDELIV:001", "smpp_submit:0x00000058"})
	if err != nil {
		t.Fatal(err)
	}
	first, _ := r.ID("smpp_receipt:UNDELIV:001")
	again, _ := r.ID("smpp_receipt:UNDELIV:001")
	fresh, _ := r.ID("rcs_vendor:airtel:429")
	if first != 1 || again != 1 || fresh != 3 {
		t.Fatalf("ids = %d, %d, %d; want 1, 1, 3", first, again, fresh)
	}
	if got := r.Code(fresh); got != "rcs_vendor:airtel:429" {
		t.Fatalf("Code(%d) = %q", fresh, got)
	}
	if none, _ := r.ID(""); none != 0 || r.Code(0) != "" {
		t.Fatal("the empty code must be id 0")
	}
	if n := len(r.Codes()); n != 3 {
		t.Fatalf("Codes() has %d entries, want 3", n)
	}
}

func TestReasonsRefusesMoreCodesThanTwelveBitsHold(t *testing.T) {
	r, _ := NewReasons(nil)
	for i := 0; i < MaxReason; i++ {
		if _, err := r.ID(string(rune('a'+i%26)) + string(rune(i))); err != nil {
			t.Fatalf("code %d: %v", i, err)
		}
	}
	if _, err := r.ID("one-too-many"); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("err = %v, want ErrOutOfRange", err)
	}
}
