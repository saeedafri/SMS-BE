package main

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
)

// recordingBoot notes the order the boot sequence calls it in.
type recordingBoot struct{ calls []string }

func (r *recordingBoot) BootSMPP(context.Context) string {
	r.calls = append(r.calls, "BootSMPP")
	return "smpp"
}

func (r *recordingBoot) BootRCS(context.Context) string {
	r.calls = append(r.calls, "BootRCS")
	return "rcs"
}

func (r *recordingBoot) RecoverSends(context.Context) {
	r.calls = append(r.calls, "RecoverSends")
}

func (r *recordingBoot) ResumeOrphanedCampaigns(context.Context) (int, error) {
	r.calls = append(r.calls, "ResumeOrphanedCampaigns")
	return 0, nil
}

// Every carrier is up before the last process's work is finished.
//
// RecoverSends ran before BootRCS. With RCS connections configured in the
// database the RCS router was still empty at that moment, so a recovered RCS
// batch went to the sandbox and was marked delivered and charged, and a
// resumed RCS campaign was refused, both within a second of every deploy.
func TestCarriersBootBeforeTheLastProcessesWorkIsFinished(t *testing.T) {
	boot := &recordingBoot{}
	bootCarriersThenResume(context.Background(), boot,
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	at := func(name string) int {
		i := slices.Index(boot.calls, name)
		if i < 0 {
			t.Fatalf("%s was never called: %v", name, boot.calls)
		}
		return i
	}
	for _, carrier := range []string{"BootSMPP", "BootRCS"} {
		for _, work := range []string{"RecoverSends", "ResumeOrphanedCampaigns"} {
			if at(carrier) > at(work) {
				t.Errorf("%s ran before %s: %v", work, carrier, boot.calls)
			}
		}
	}
	if at("RecoverSends") > at("ResumeOrphanedCampaigns") {
		t.Errorf("campaigns resumed before the journal's sends were finished: %v", boot.calls)
	}
}
