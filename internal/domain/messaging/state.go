// Package messaging owns the message lifecycle: what states exist, which
// transitions are legal, and what each one means for money.
package messaging

import "strings"

// State is where a message is in its life. These are our internal states; the
// dashboard contract collapses them to a smaller set (see ContractStatus).
//
// The distinction that matters most: Accepted means a carrier took the message,
// Delivered means a handset confirmed it. Merging those two is the dishonesty
// this product exists to compete against, so they are separate states and the
// type system keeps them apart.
type State string

const (
	StateQueued      State = "queued"
	StateSubmitting  State = "submitting"
	StateSubmitted   State = "submitted"
	StateAccepted    State = "accepted"
	StateDelivered   State = "delivered"
	StateUndelivered State = "undelivered"
	StateRejected    State = "rejected"
	// StateCarrierRejected is the carrier refusing a message we DID dispatch.
	//
	// Split out from StateRejected, which now means only "we would not take
	// it". Both release the hold and neither reaches a handset, but they are
	// different facts about who said no, and they lead to different fixes: a
	// submit refusal is configuration the sender can correct, a carrier
	// rejection is not. Collapsing them meant the log told a customer we had
	// refused a message we had in fact sent.
	StateCarrierRejected State = "carrier_rejected"
	StateExpired         State = "expired"
)

// legalTransitions is the whole state machine in one place. A transition
// absent from this map is a bug, not an edge case — and a carrier replaying a
// receipt must not be able to walk a message backwards out of a terminal state.
var legalTransitions = map[State][]State{
	// Rejected is reachable only BEFORE submission — it is our own gate saying
	// no. Once a message has been handed over, a refusal is the carrier's and
	// lands in CarrierRejected.
	// Queued can expire: a process that died between recording a message and
	// handing it to an operator leaves it queued with its hold taken, and the
	// reconciler is what gives that money back.
	StateQueued:     {StateSubmitting, StateRejected, StateExpired},
	StateSubmitting: {StateSubmitted, StateRejected},
	// Submitted can be settled by a delivery report directly. It is where a
	// send whose reply was lost waits (SUBMIT_TIMEOUT); when the carrier filed
	// it under an id Relay chose (Jio, Vi, Google), the carrier's report finds
	// it, and the report is proof the carrier took it. Delivered keeps the
	// hold as the charge, as after accepted; undelivered releases it. Without
	// these, the delivered message waited for the reconciler and was refunded.
	StateSubmitted: {StateAccepted, StateCarrierRejected, StateExpired,
		StateDelivered, StateUndelivered},
	StateAccepted: {StateDelivered, StateUndelivered, StateExpired},
	// Terminal states go nowhere.
	StateDelivered:       {},
	StateUndelivered:     {},
	StateRejected:        {},
	StateCarrierRejected: {},
	StateExpired:         {},
}

func CanTransition(from, to State) bool {
	for _, allowed := range legalTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// CanReach reports whether a message in from can end up in to through legal
// transitions: one step or several. A late submit outcome is the case — the
// send path writes a queued message straight to accepted or carrier_rejected,
// the submit in between unrecorded — and it must still not move a message
// anywhere the lifecycle does not lead, least of all out of a terminal state.
func CanReach(from, to State) bool {
	seen := map[State]bool{from: true}
	next := []State{from}
	for len(next) > 0 {
		state := next[0]
		next = next[1:]
		for _, after := range legalTransitions[state] {
			if after == to {
				return true
			}
			if !seen[after] {
				seen[after] = true
				next = append(next, after)
			}
		}
	}
	return false
}

// IsTerminal reports a state a message can never leave. The reconciler uses
// this to decide what still needs chasing.
func IsTerminal(state State) bool {
	return len(legalTransitions[state]) == 0
}

// BillingEffect is what a transition does to the money held against a message.
type BillingEffect string

const (
	// EffectNone leaves the hold in place: the message is still in flight.
	EffectNone BillingEffect = "none"
	// EffectCharge converts a hold into a real charge. Reached only by a
	// handset-confirmed delivery — this is "no charge for undelivered",
	// implemented as a state machine rather than promised in a report.
	EffectCharge BillingEffect = "charge"
	// EffectRelease returns held money to the wallet.
	EffectRelease BillingEffect = "release"
)

func EffectOf(state State) BillingEffect {
	switch state {
	case StateDelivered:
		return EffectCharge
	case StateUndelivered, StateRejected, StateCarrierRejected, StateExpired:
		return EffectRelease
	default:
		return EffectNone
	}
}

// ContractStatus maps an internal state to the dashboard contract's
// MessageStatus.
//
// Accepted maps to "sent", NOT "delivered". That single line is where the
// honesty claim is kept or broken: a carrier accepting a message is not a
// handset receiving it, and the UI must never show otherwise.
//
// Rejected maps to "rejected" and no longer collapses into "failed". Those are
// the two moments a customer actually tells apart — "we would not take it"
// versus "we took it and it did not arrive" — and they lead to different
// fixes: one is a configuration the sender can correct, the other is not. The
// log could only spell the second until MessageStatus gained `rejected`, so
// the send result and the log disagreed about the same message. They no longer
// do.
func ContractStatus(state State) string {
	switch state {
	case StateQueued, StateSubmitting:
		return "queued"
	case StateSubmitted, StateAccepted:
		return "sent"
	case StateDelivered:
		return "delivered"
	case StateRejected:
		return "rejected"
	case StateUndelivered, StateCarrierRejected, StateExpired:
		// A carrier rejection is a failure, not a refusal. We accepted the
		// message and dispatched it; the operator is who said no.
		return "failed"
	default:
		return "queued"
	}
}

// ErrorClass groups failure reasons for the logs explorer, so a user can tell
// "the number is unreachable" from "we blocked it ourselves".
type ErrorClass string

const (
	ErrorBlocked     ErrorClass = "blocked"
	ErrorUnreachable ErrorClass = "unreachable"
	ErrorRejected    ErrorClass = "rejected"
	ErrorExpired     ErrorClass = "expired"
)

// ClassifyCarrierError maps a carrier's code to a class and a plain-language
// explanation. The PRD calls carrier error dictionaries a differentiator:
// "DELIVRD/UNDELIV/107" tells a developer nothing on its own.
func ClassifyCarrierError(code string) (ErrorClass, string) {
	// An SMPP delivery receipt's error is "stat:err", e.g. UNDELIV:001. The
	// stat decides the class; the operator's err value refines it once their
	// error tables arrive, and is kept in the message meanwhile.
	if stat, _, receipt := strings.Cut(code, ":"); receipt {
		switch stat {
		case "EXPIRD", "EXPIRED":
			return ErrorExpired, "The carrier could not deliver within the validity period (" + code + ")."
		case "UNDELIV":
			return ErrorUnreachable, "The handset could not be reached (" + code + ")."
		case "REJECTD", "DELETED", "UNKNOWN":
			return ErrorRejected, "The carrier rejected this message (" + code + ")."
		}
	}
	switch code {
	case "":
		return "", ""
	case "ABSENT_SUBSCRIBER", "UNKNOWN_SUBSCRIBER":
		return ErrorUnreachable, "That number is not in service on the carrier's network."
	case "HANDSET_BUSY", "PHONE_OFF":
		return ErrorUnreachable, "The handset was unreachable for the whole validity period."
	case "DND_BLOCKED":
		return ErrorBlocked, "The recipient is on the national do-not-disturb register for this message category."
	case "SPAM_BLOCKED":
		return ErrorBlocked, "The carrier's spam filter blocked this message. Check the template wording and sender registration."
	case "INVALID_SENDER":
		return ErrorRejected, "The sender ID is not registered for this route. Check its DLT/10DLC registration."
	case "TEMPLATE_MISMATCH":
		return ErrorRejected, "The message body does not match the registered template exactly."
	case "EXPIRED":
		return ErrorExpired, "The carrier could not deliver within the validity period."
	default:
		return ErrorRejected, "The carrier rejected this message (" + code + ")."
	}
}
