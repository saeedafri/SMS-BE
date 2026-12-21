package main

import (
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

// airtelRun prepares an Airtel run on both sides: the fake learns each
// customer id (its sub-account, token and TPS), and the specs are the
// rcs_connections rows Relay will hold for them, shaped as production's
// (settings baseUrl, customerId, subAccountId; secret authToken). It switches
// rcsVendor to Airtel, so every agent and template provisioned afterwards
// carries an Airtel id the fake knows.
//
// agents is how many tenants (one agent each) the run will provision. With
// pin, agent i is linked at Airtel to customer id i mod accounts alone and
// claimed by that connection, which is how Airtel's "not linked with this
// subAccountId" rule plays out if every brand's agent lives on one account;
// without, every agent is linked to every customer id and Relay spreads each
// agent's traffic over all of them by TPS.
func airtelRun(fake *airtel, host, port string, accounts, agents int, pin bool) []rcsConnectionSpec {
	baseURL := "http://" + net.JoinHostPort(host, port) + airtelGatewayPrefix
	stamp := fmt.Sprintf("%x", time.Now().UnixNano())
	stamp = stamp[len(stamp)-8:]
	accounts = max(accounts, 1)
	specs := make([]rcsConnectionSpec, accounts)
	customers := make([]string, accounts)
	for i := range specs {
		customer := fmt.Sprintf("Profile_lt%s_%02d", stamp, i)
		subAccount, token := uuid.NewString(), airtelToken(customer)
		fake.addCustomer(customer, subAccount, token, *airtelTPS, *airtelLimiter, *airtelBurst)
		customers[i] = customer
		specs[i] = rcsConnectionSpec{
			settings: map[string]string{"baseUrl": baseURL, "customerId": customer, "subAccountId": subAccount},
			secrets:  map[string]string{"authToken": token}}
	}
	agentName := func(i int64) string { return fmt.Sprintf("airtel_iq_lt%s_%04d_agent", stamp, i) }
	pinned := map[string]bool{}
	if pin {
		for i := range agents {
			agent, j := agentName(int64(i)), i%accounts
			specs[j].agents = append(specs[j].agents, agent)
			fake.linkAgent(agent, customers[j])
			pinned[agent] = true
		}
	}
	var next atomic.Int64
	rcsVendor = rcsProfile{vendor: "airtel", carrier: "AIRTEL", label: rcsLabels[1],
		agentID: func() string { return agentName(next.Add(1) - 1) },
		launched: func(agent string) {
			if !pinned[agent] {
				fake.linkAgent(agent) // every customer id
			}
		},
		templateID: func(agent string) string {
			id := airtelID(time.Now(), fake.nextID.Add(1))
			fake.addTemplate(id, agent, 1) // the one variable, {{firstName}}
			return id
		}}
	return specs
}

// webhookFormat is the poster's body for the Airtel fake's events.
func (a *airtel) webhookFormat() func(webhookEvent) string {
	return func(event webhookEvent) string {
		now := time.Now()
		return airtelWebhookBody(event, airtelID(now, a.nextEvent.Add(1)), now)
	}
}

// webhookURL is the API's carrier webhook route for a vendor.
func webhookURL(apiURL, vendor, token string) string {
	return strings.TrimRight(apiURL, "/") + "/v1/carrier-webhooks/rcs/" + vendor + "/" + token
}
