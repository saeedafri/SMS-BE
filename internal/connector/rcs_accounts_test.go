package connector

import (
	"context"
	"fmt"
	"testing"
)

// holdingGateway is a Jio-like account: it claims the assistants it holds.
type holdingGateway struct {
	*scriptedSender
	holds map[string]bool
}

func (g *holdingGateway) HoldsAgent(agent string) bool { return g.holds[agent] }

func gw(name string) *scriptedSender {
	return &scriptedSender{recordingGateway: recordingGateway{name: name}}
}

func accountOf(id, carrier string, gateway RCSGateway, tps int, agents ...string) RCSAccount {
	return RCSAccount{ID: id, Carrier: carrier, Version: "1", Rate: RCSRate{TPS: tps}, Agents: agents,
		Build: func() (RCSGateway, error) { return gateway, nil }}
}

func noPacing() *RCSRouter {
	return &RCSRouter{NewLimiter: func(string, RCSRate) RateLimiter { return nil }}
}

func sentBy(g *scriptedSender) int { return int(g.calls.Load()) }

// An Airtel agent is linked to one customer id and refused under any other
// (Airtel IQ validation error 6), so each message goes out on the account
// that lists its agent.
func TestEachRCSMessageGoesOutOnTheAccountItsAgentIsLaunchedUnder(t *testing.T) {
	first, second := gw("airtel"), gw("airtel")
	router := noPacing()
	router.Sync([]RCSAccount{accountOf("acct-1", "AIRTEL", first, 40, "bank_agent"),
		accountOf("acct-2", "AIRTEL", second, 40, "shop_agent")})
	receipts, err := router.Submit(context.Background(), []Submission{
		{MessageID: "1", Carrier: "AIRTEL", AgentID: "bank_agent"},
		{MessageID: "2", Carrier: "AIRTEL", AgentID: "shop_agent"},
		{MessageID: "3", Carrier: "AIRTEL", AgentID: "shop_agent"},
		{MessageID: "4", Carrier: "AIRTEL", AgentID: "unknown_agent"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sentBy(first) != 1 || sentBy(second) != 2 {
		t.Errorf("acct-1 sent %d, acct-2 sent %d; want 1 and 2", sentBy(first), sentBy(second))
	}
	codes := map[string]string{}
	for _, r := range receipts {
		codes[r.MessageID] = r.ErrorCode
	}
	if codes["4"] != "NO_RCS_CONNECTION" {
		t.Errorf("an agent no account serves = %q, want NO_RCS_CONNECTION", codes["4"])
	}
	if g, _ := router.ForAgent("AIRTEL", "shop_agent"); g != RCSGateway(second) {
		t.Error("ForAgent did not answer with the account that serves the agent")
	}
}

// Several accounts serving one agent share its traffic by their TPS: that is
// how 246 Airtel customer ids or 445 Jio accounts add up (carrier-apis.md §2).
func TestAnAgentOnSeveralAccountsIsSpreadByTheirTPS(t *testing.T) {
	big, small := gw("jio"), gw("jio")
	router := noPacing()
	router.Sync([]RCSAccount{accountOf("acct-big", "JIO", big, 300, "brand"),
		accountOf("acct-small", "JIO", small, 100, "brand")})
	batch := make([]Submission, 400)
	for i := range batch {
		batch[i] = Submission{MessageID: fmt.Sprint(i), Carrier: "JIO", AgentID: "brand"}
	}
	if _, err := router.Submit(context.Background(), batch); err != nil {
		t.Fatal(err)
	}
	if sentBy(big) != 300 || sentBy(small) != 100 {
		t.Errorf("split %d / %d, want 300 / 100 by TPS", sentBy(big), sentBy(small))
	}
}

// A single account that lists nothing serves every agent, as before
// migration 00105; an account listing nothing also takes the agents no other
// account claims.
func TestAnAccountListingNoAgentsServesTheUnclaimedOnes(t *testing.T) {
	open, listed := gw("vi"), gw("vi")
	router := noPacing()
	router.Sync([]RCSAccount{accountOf("acct-open", "VI", open, 0),
		accountOf("acct-listed", "VI", listed, 0, "bot-1")})
	if _, err := router.Submit(context.Background(), []Submission{
		{MessageID: "1", Carrier: "VI", AgentID: "bot-1"},
		{MessageID: "2", Carrier: "VI", AgentID: "bot-2"},
	}); err != nil {
		t.Fatal(err)
	}
	if sentBy(open) != 1 || sentBy(listed) != 1 {
		t.Errorf("open sent %d, listed sent %d; want one each", sentBy(open), sentBy(listed))
	}
}

// Jio issues a secret per assistant, so a Jio account claims the assistants it
// holds with no list to keep in step.
func TestAJioAccountClaimsTheAssistantsItHolds(t *testing.T) {
	a := &holdingGateway{scriptedSender: gw("jio"), holds: map[string]bool{"assistant-a": true}}
	b := &holdingGateway{scriptedSender: gw("jio"), holds: map[string]bool{"assistant-b": true}}
	router := noPacing()
	router.Sync([]RCSAccount{accountOf("jio-1", "JIO", a, 200), accountOf("jio-2", "JIO", b, 200)})
	for i := range 4 {
		if _, err := router.Submit(context.Background(), []Submission{
			{MessageID: fmt.Sprint("b", i), Carrier: "JIO", AgentID: "assistant-b"}}); err != nil {
			t.Fatal(err)
		}
	}
	if a.calls.Load() != 0 || b.calls.Load() != 4 {
		t.Errorf("jio-1 sent %d, jio-2 sent %d; want everything on jio-2", a.calls.Load(), b.calls.Load())
	}
}

// A reload that changes nothing keeps each account's pacing state; a removed
// account stops receiving traffic.
func TestAReloadKeepsUnchangedAccountsAndDropsRemovedOnes(t *testing.T) {
	first, second := gw("airtel"), gw("airtel")
	router := noPacing()
	router.Sync([]RCSAccount{accountOf("a1", "AIRTEL", first, 40), accountOf("a2", "AIRTEL", second, 40)})
	before := router.accounts["a1"]
	failures := router.Sync([]RCSAccount{accountOf("a1", "AIRTEL", first, 40)})
	if len(failures) != 0 || router.accounts["a1"] != before {
		t.Error("an unchanged account was rebuilt, losing its pace and pause")
	}
	if _, held := router.Gateway("a2"); held {
		t.Error("a removed account is still held")
	}
	if carriers := router.Carriers(); len(carriers) != 1 || carriers[0] != "AIRTEL" {
		t.Errorf("carriers = %v, want AIRTEL once whatever its accounts", carriers)
	}
}
