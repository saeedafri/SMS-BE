package sending

import (
	"context"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// IdempotencyRef names the idempotency key a send was claimed under.
type IdempotencyRef struct {
	Scope string `json:"s"`
	Key   string `json:"k"`
}

// KeyedOutcome is the answer one keyed send was given.
type KeyedOutcome struct {
	IdempotencyRef
	Result SendResult
}

// IdempotencyRecorder stores keyed sends' answers on their keys. It lives in
// the API, which owns the stored response's shape; the send path only says
// which key got which answer.
//
// Why the batch writes it and not only the handler: the handler was the one
// writer, so a send that went out after its handler stopped waiting (a
// coalescer timeout, a crash, a deploy) left its key claimed with no outcome.
// Five minutes later the client's retry took the stale claim over and the
// message was sent and charged a second time (review 2026-12-20, findings 1
// and 4). Every write is "only if still empty", so the handler and the batch
// writing the same answer is harmless.
type IdempotencyRecorder interface {
	// CompleteKeyedSends stores each answer on its key, if the key has none.
	CompleteKeyedSends(ctx context.Context, tenant uuid.UUID, outcomes []KeyedOutcome) error
	// ReleaseKeyedSends gives back claims whose sends never happened, so a
	// retry is a real attempt instead of waiting for the claim to go stale.
	ReleaseKeyedSends(ctx context.Context, tenant uuid.UUID, refs []IdempotencyRef) error
}

// answerFor is the answer a send recorded as this first row was given: queued
// with its cost, or refused by the gate with its reason. acceptBatch answers
// callers from it and RecoverSends stores it on their keys, so a retry after a
// crash replays exactly what the caller was (or would have been) told.
func answerFor(record store.MessageRecord) SendResult {
	result := SendResult{MessageID: record.ID,
		Status:    messaging.ContractStatus(messaging.State(record.Status)),
		CostMinor: record.CostMinor, Currency: record.Currency, Segments: int(record.Segments)}
	if record.Status == string(messaging.StateRejected) {
		result.CostMinor = 0
		if record.ErrorCode != nil {
			result.FailureCode = *record.ErrorCode
		}
	}
	return result
}

// keyedOutcomes groups by tenant the answers of the keyed messages among
// records, each built by answerFor.
func keyedOutcomes(records []store.MessageRecord, keys map[uuid.UUID]IdempotencyRef) map[uuid.UUID][]KeyedOutcome {
	if len(keys) == 0 {
		return nil
	}
	out := map[uuid.UUID][]KeyedOutcome{}
	for _, record := range records {
		ref, keyed := keys[record.ID]
		if !keyed {
			continue
		}
		out[record.TenantID] = append(out[record.TenantID],
			KeyedOutcome{IdempotencyRef: ref, Result: answerFor(record)})
	}
	return out
}

// completeKeys stores the answers on their keys, one round trip per tenant.
func (s *Service) completeKeys(ctx context.Context, outcomes map[uuid.UUID][]KeyedOutcome) error {
	if s.Idempotency == nil {
		return nil
	}
	for tenant, batch := range outcomes {
		if err := s.Idempotency.CompleteKeyedSends(ctx, tenant, batch); err != nil {
			return err
		}
	}
	return nil
}

// releaseKeys gives back the claims of keyed sends that never happened.
func (s *Service) releaseKeys(ctx context.Context, refs map[uuid.UUID][]IdempotencyRef) error {
	if s.Idempotency == nil {
		return nil
	}
	for tenant, batch := range refs {
		if err := s.Idempotency.ReleaseKeyedSends(ctx, tenant, batch); err != nil {
			return err
		}
	}
	return nil
}
