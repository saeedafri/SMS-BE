package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/store"
)

const (
	rcsRouteLabel      = "Load test RCS route"
	perRCSMessageMinor = 35 // pricing_rates IN/RCS
)

// rcsLabels is every label a load-test connection has carried, so a run of
// one vendor cleans up after a run of the other.
var rcsLabels = []string{"Load test Trustsignal", "Load test Airtel"}

// rcsProfile is what differs between the fake carriers on Relay's side: the
// names its rows carry, and the ids the carrier would have issued for agents
// and templates. The Airtel profile also tells the fake about each one, as
// Airtel's onboarding team and template review would.
type rcsProfile struct {
	vendor  string // rcs_connections.vendor and templates.carrier_vendor
	carrier string // routes.carrier and rcs_agent_carrier_launches.carrier
	label   string // the run's rcs_connections.label

	agentID    func() string               // the carrier's id for a newly launched agent
	launched   func(agentID string)        // the agent is live at the carrier
	templateID func(agentID string) string // the carrier's id for an approved template
}

// rcsVendor is the run's carrier; main replaces it for --rcs-vendor airtel.
var rcsVendor = trustsignalProfile()

func trustsignalProfile() rcsProfile {
	return rcsProfile{vendor: "trustsignal", carrier: "TRUSTSIGNAL", label: rcsLabels[0],
		agentID:    func() string { return "lt-bot-" + shortID() },
		launched:   func(string) {},
		templateID: func(string) string { return "lt-tpl-" + shortID() }}
}

func shortID() string { return strings.ReplaceAll(uuid.NewString()[:13], "-", "") }

// rcsConnectionSpec is one carrier account to create.
type rcsConnectionSpec struct {
	settings map[string]string
	secrets  map[string]string // the shape api.RCSSecrets opens
	agents   []string          // carrier agent ids it claims; none serves every agent
}

// rcsAccounts are the run's connections to the fake carrier and its route.
type rcsAccounts struct {
	connections []uuid.UUID
	route       string
}

// openRCSAccounts points the API at the fake carrier: one rcs_connections row
// per spec in the API's environment (secrets sealed with the API's own key,
// as operator-admin rcs-connection add does; that command reads the key from
// a terminal only), each with max_tps LOADTEST_RCS_TPS, and an active RCS
// route for IN to the carrier through the operator API. An earlier run's
// leftovers are retired first; anyone else's active account of the vendor is
// refused, never replaced.
func openRCSAccounts(ctx context.Context, operator client, admin *pgxpool.Pool, box *secrets.Box,
	specs []rcsConnectionSpec, environment string) (rcsAccounts, error) {

	var out rcsAccounts
	if err := closeRCS(ctx, operator, admin, "", nil); err != nil {
		return out, err
	}
	var other string
	if err := admin.QueryRow(ctx, `SELECT label FROM rcs_connections
		WHERE vendor = $1 AND environment = $2 AND status = 'active'`, rcsVendor.vendor, environment).Scan(&other); err == nil {
		return out, fmt.Errorf("%s account %q is active in %s; refusing to replace it", rcsVendor.vendor, other, environment)
	}
	// A contracted rate for the fake account, as an operator sets one for a
	// real carrier with `operator-admin rcs-connection rate`: in-flight sends
	// are then sized TPS x round trip (up to 2,048) instead of the unpaced 512,
	// which otherwise caps one account near 10,000 sends/s at 50 ms.
	tps, _ := strconv.Atoi(os.Getenv("LOADTEST_RCS_TPS"))
	for i, spec := range specs {
		plain, _ := json.Marshal(spec.secrets)
		sealed, err := box.Encrypt(string(plain))
		if err != nil {
			return out, err
		}
		created, err := store.CreateRCSConnection(ctx, admin, store.RCSConnection{
			Label: rcsVendor.label, Vendor: rcsVendor.vendor, Environment: environment,
			Settings: spec.settings, SecretsSealed: &sealed})
		if err != nil {
			return out, fmt.Errorf("account %d: %w", i, err)
		}
		out.connections = append(out.connections, created.ID)
		if tps > 0 {
			if _, err := admin.Exec(ctx, `UPDATE rcs_connections SET max_tps = $1 WHERE id = $2`, tps, created.ID); err != nil {
				return out, err
			}
		}
		// Claimed before the account is active, so the API's first reload
		// already routes each agent only to the account its carrier linked it to.
		if len(spec.agents) > 0 {
			if _, err := store.SetRCSConnectionAgents(ctx, admin, created.ID, spec.agents); err != nil {
				return out, err
			}
		}
		if _, err := store.SetRCSConnectionStatus(ctx, admin, created.ID, "active"); err != nil {
			return out, err
		}
	}
	var route struct {
		ID string `json:"id"`
	}
	if err := operator.call("POST", "/v1/operator/routes", map[string]any{
		"country": "IN", "channel": "RCS", "carrier": rcsVendor.carrier, "label": rcsRouteLabel,
		"complianceStanding": "registered", "costPerSegmentMinor": 20, "currency": "INR",
	}, &route); err != nil {
		return out, err
	}
	out.route = route.ID
	return out, operator.call("POST", "/v1/operator/routes/"+route.ID+"/enable", nil, nil)
}

// waitRCS waits for the API's once-a-minute reload to build the gateway: the
// reload records the connection's health the first time it holds it.
func waitRCS(ctx context.Context, admin *pgxpool.Pool, connection uuid.UUID, within time.Duration) error {
	by := time.Now().Add(within)
	for {
		var health string
		var lastError *string
		if err := admin.QueryRow(ctx, `SELECT health_status, last_error FROM rcs_connections WHERE id = $1`,
			connection).Scan(&health, &lastError); err != nil {
			return err
		}
		switch health {
		case "ok":
			return nil
		case "error":
			return fmt.Errorf("the API could not build the %s gateway: %v", rcsVendor.vendor, deref(lastError))
		}
		if time.Now().After(by) {
			return fmt.Errorf("the API did not load the %s connection within %s", rcsVendor.vendor, within)
		}
		time.Sleep(time.Second)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// closeRCS removes the run's route and connections; with none named it finds
// every load-test one, of either vendor, by label.
func closeRCS(ctx context.Context, operator client, admin *pgxpool.Pool, route string, connections []uuid.UUID) error {
	routes := []string{route}
	if route == "" {
		var page struct {
			Routes []struct {
				ID, Label, Channel string
			} `json:"routes"`
		}
		if err := operator.call("GET", "/v1/operator/routes", nil, &page); err != nil {
			return err
		}
		routes = nil
		for _, r := range page.Routes {
			if r.Label == rcsRouteLabel && r.Channel == "RCS" {
				routes = append(routes, r.ID)
			}
		}
	}
	var errs []error
	for _, id := range routes {
		if id == "" {
			continue
		}
		_ = operator.call("POST", "/v1/operator/routes/"+id+"/disable", nil, nil)
		errs = append(errs, operator.call("DELETE", "/v1/operator/routes/"+id, nil, nil))
	}
	if len(connections) > 0 {
		_, err := admin.Exec(ctx, `DELETE FROM rcs_connections WHERE id = ANY($1)`, connections)
		errs = append(errs, err)
	} else {
		_, err := admin.Exec(ctx, `DELETE FROM rcs_connections WHERE label = ANY($1)`, rcsLabels)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// provisionRCSSender gives the tenant what an RCS campaign needs: an agent
// (created through the API, which needs the RCS corridor openRCSAccounts
// opened), its launch on the run's carrier approved with the carrier's agent
// id, an approved RCS sender carrying the agent, and an RCS template approved
// at the carrier. What an operator or the carrier approves is written in SQL,
// as the API tests do.
func provisionRCSSender(ctx context.Context, t *tenant, admin *pgxpool.Pool) error {
	var agent struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/rcs/agents", map[string]any{
		"displayName": "Load test RCS", "country": "IN", "useCase": "TRANSACTIONAL"}, &agent); err != nil {
		return err
	}
	t.Agent = rcsVendor.agentID()
	if _, err := admin.Exec(ctx, `
		INSERT INTO rcs_agent_carrier_launches (agent_id, tenant_id, carrier, status, carrier_agent_id, submitted_at)
		VALUES ($1, $2, $3, 'approved', $4, now())`, agent.ID, t.ID, rcsVendor.carrier, t.Agent); err != nil {
		return fmt.Errorf("launch agent: %w", err)
	}
	rcsVendor.launched(t.Agent)
	if err := admin.QueryRow(ctx, `
		INSERT INTO sender_ids (tenant_id, header, channel, country, status, rcs_agent_id)
		VALUES ($1, 'LOADRCS', 'RCS', 'IN', 'approved', $2) RETURNING id`, t.ID, agent.ID).Scan(&t.Sender); err != nil {
		return fmt.Errorf("rcs sender: %w", err)
	}
	var err error
	if t.Template, err = insertRCSTemplate(ctx, admin, t, "Load test RCS order update"); err != nil {
		return fmt.Errorf("rcs template: %w", err)
	}
	return nil
}

// insertRCSTemplate adds an approved RCS template under the tenant's sender
// with its own carrier template id, registered with the run's carrier.
func insertRCSTemplate(ctx context.Context, admin *pgxpool.Pool, t *tenant, name string) (string, error) {
	content, _ := json.Marshal(map[string]any{"kind": "text",
		"text": "Hi {{firstName}}, your order has shipped and arrives tomorrow.", "suggestions": []any{}})
	var id string
	err := admin.QueryRow(ctx, `
		INSERT INTO templates (tenant_id, sender_id, name, channel, country, variables, status, category,
		    rcs_content, carrier_vendor, carrier_template_id, carrier_status, carrier_submitted_at)
		VALUES ($1, $2, $3, 'RCS', 'IN', $4, 'approved', 'UTILITY',
		    $5, $6, $7, 'approved', now()) RETURNING id`,
		t.ID, t.Sender, name, []string{"firstName"}, content, rcsVendor.vendor,
		rcsVendor.templateID(t.Agent)).Scan(&id)
	return id, err
}
