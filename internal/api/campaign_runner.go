package api

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// campaignRunner fans campaigns out in the background, several at once.
//
// A campaign used to be sent inside the request that created it, and the
// scheduler sent due campaigns one after another. Three crore recipients at the
// rate an operator allows is most of a day: no request lives that long, and ten
// tenants' campaigns due at nine would have gone out one at a time. Here every
// campaign gets its own goroutine, up to a limit; the rest wait their turn,
// still 'queued'.
type campaignRunner struct {
	slots   chan struct{}
	running sync.Map // campaign id -> struct{}
	wg      sync.WaitGroup
	stop    chan struct{}
}

// StartCampaignRunner turns on background fan-out with at most concurrency
// campaigns sending at once. Until it is called — and in tests — a campaign is
// sent inside the request that launches it.
func (s *Server) StartCampaignRunner(concurrency int) {
	s.runner = &campaignRunner{slots: make(chan struct{}, concurrency), stop: make(chan struct{})}
}

// StopCampaignRunner asks every campaign to stop after the page in hand and
// waits up to wait for them. They stay 'sending' with their cursors saved, and
// the next process resumes them. Called before the binds close: a campaign
// still paging after that would refuse the rest of its list for want of a bind.
func (s *Server) StopCampaignRunner(wait time.Duration) {
	runner := s.runner
	if runner == nil {
		return
	}
	close(runner.stop)
	done := make(chan struct{})
	go func() { runner.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		s.Logger.Warn("campaigns still sending at shutdown; they resume from their cursors")
	}
}

// launchInBackground hands a campaign to the runner. false means there is no
// runner and the caller sends it itself.
func (s *Server) launchInBackground(identity store.Identity, campaign store.Campaign) bool {
	runner := s.runner
	if runner == nil {
		return false
	}
	if _, already := runner.running.LoadOrStore(campaign.ID, struct{}{}); already {
		return true
	}
	runner.wg.Add(1)
	go func() {
		defer runner.wg.Done()
		defer runner.running.Delete(campaign.ID)
		select {
		case runner.slots <- struct{}{}:
		case <-runner.stop:
			return // shutting down before it started: still queued, picked up again
		}
		defer func() { <-runner.slots }()
		defer func() {
			// A panic in fan-out must not take the process down. The campaign
			// stays 'sending' and the sweep resumes it from its cursor.
			if recovered := recover(); recovered != nil && s.Logger != nil {
				s.Logger.Error("campaign fan-out panicked", "campaign", campaign.ID, "panic", recovered)
			}
		}()
		ctx := sending.WithStop(context.Background(), runner.stop)
		service := s.sendingService(ctx)
		if service == nil {
			s.Logger.Warn("campaign not started: no send path", "campaign", campaign.ID)
			return
		}
		started := time.Now()
		sent, failed, err := service.LaunchCampaign(ctx, identity, campaign)
		if err != nil {
			s.Logger.Warn("campaign fan-out stopped", "campaign", campaign.ID, "sent", sent,
				"failed", failed, "error", err)
			return
		}
		s.Logger.Info("campaign fanned out", "campaign", campaign.ID, "sent", sent,
			"failed", failed, "seconds", int(time.Since(started).Seconds()))
	}()
	return true
}

// campaignRunning reports whether this process is fanning the campaign out.
func (s *Server) campaignRunning(id uuid.UUID) bool {
	if s.runner == nil {
		return false
	}
	_, running := s.runner.running.Load(id)
	return running
}

// ContinueCampaign continues a campaign left 'sending' by a process that is gone:
// from its saved cursor, so nobody already sent to is sent to again. false when
// it is running here, or cannot be read.
func (s *Server) ContinueCampaign(ctx context.Context, tenantID, campaignID uuid.UUID) bool {
	if s.runner == nil || s.campaignRunning(campaignID) {
		return false
	}
	identity := store.Identity{TenantID: tenantID}
	campaign, err := store.GetCampaign(ctx, s.DB, identity, campaignID)
	if err != nil || campaign.Status != "sending" {
		return false
	}
	s.Logger.Info("resuming campaign left sending", "campaign", campaignID)
	return s.launchInBackground(identity, campaign)
}

// ResumeOrphanedCampaigns starts, at boot, every campaign the last process
// left 'sending' or never got to ('queued'). Nothing in this process is
// running yet, so all of them are orphans.
func (s *Server) ResumeOrphanedCampaigns(ctx context.Context) (int, error) {
	if s.runner == nil || s.OperatorDB == nil {
		return 0, nil
	}
	clickhouse, err := s.clickhouse(ctx)
	if err != nil {
		return 0, err
	}
	resumed, err := sending.ReconcileStuckCampaigns(ctx, s.OperatorDB, s.DB, clickhouse, time.Nanosecond, 1000, s)
	queued, queuedErr := store.QueuedCampaigns(ctx, s.OperatorDB, 1000)
	for _, entry := range queued {
		identity := store.Identity{TenantID: entry.TenantID}
		campaign, readErr := store.GetCampaign(ctx, s.DB, identity, entry.ID)
		if readErr == nil && campaign.Status == "queued" && s.launchInBackground(identity, campaign) {
			resumed++
		}
	}
	return resumed, errors.Join(err, queuedErr)
}
