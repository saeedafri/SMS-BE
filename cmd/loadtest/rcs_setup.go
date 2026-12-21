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
	rcsCarrier         = "TRUSTSIGNAL"
	rcsConnectionLabel = "Load test Trustsignal"
	rcsRouteLabel      = "Load test RCS route"
	perRCSMessageMinor = 35 // pricing_rates IN/RCS
)

// rcsAccount is the Trustsignal account the API sends this run through.
type rcsAccount struct {
	connection uuid.UUID
	route      string
}

// openRCS points the API at the fake Trustsignal: an RCS connection for
// trustsignal in the API's environment (sealed with the API's own key, as
// operator-admin rcs-connection add does; that command reads the key from a
// terminal only) and an active RCS route for IN through the operator API.
// An earlier run's leftovers are retired first; anyone else's active
// trustsignal account is refused, never replaced.
func openRCS(ctx context.Context, operator client, admin *pgxpool.Pool, box *secrets.Box,
	baseURL, apiKey, environment string) (rcsAccount, error) {

	if err := closeRCS(ctx, operator, admin, rcsAccount{}); err != nil {
		return rcsAccount{}, err
	}
	var other string
	err := admin.QueryRow(ctx, `SELECT label FROM rcs_connections
		WHERE vendor = 'trustsignal' AND environment = $1 AND status = 'active'`, environment).Scan(&other)
	if err == nil {
		return rcsAccount{}, fmt.Errorf("trustsignal account %q is active in %s; refusing to replace it", other, environment)
	}
	// The shape api.RCSSecrets opens.
	plain, _ := json.Marshal(map[string]string{"apiKey": apiKey})
	sealed, err := box.Encrypt(string(plain))
	if err != nil {
		return rcsAccount{}, err
	}
	created, err := store.CreateRCSConnection(ctx, admin, store.RCSConnection{
		Label: rcsConnectionLabel, Vendor: "trustsignal", Environment: environment,
		Settings: map[string]string{"baseUrl": baseURL}, SecretsSealed: &sealed})
	if err != nil {
		return rcsAccount{}, err
	}
	account := rcsAccount{connection: created.ID}
	// A contracted rate for the fake account, as an operator sets one for a
	// real carrier with `operator-admin rcs-connection rate`: in-flight sends
	// are then sized TPS x round trip (up to 2,048) instead of the unpaced 512,
	// which otherwise caps one account near 10,000 sends/s at 50 ms.
	if tps, _ := strconv.Atoi(os.Getenv("LOADTEST_RCS_TPS")); tps > 0 {
		if _, err := admin.Exec(ctx, `UPDATE rcs_connections SET max_tps = $1 WHERE id = $2`, tps, created.ID); err != nil {
			return account, err
		}
	}
	if _, err := store.SetRCSConnectionStatus(ctx, admin, created.ID, "active"); err != nil {
		return account, err
	}

	var route struct {
		ID string `json:"id"`
	}
	if err := operator.call("POST", "/v1/operator/routes", map[string]any{
		"country": "IN", "channel": "RCS", "carrier": rcsCarrier, "label": rcsRouteLabel,
		"complianceStanding": "registered", "costPerSegmentMinor": 20, "currency": "INR",
	}, &route); err != nil {
		return account, err
	}
	account.route = route.ID
	if err := operator.call("POST", "/v1/operator/routes/"+route.ID+"/enable", nil, nil); err != nil {
		return account, err
	}
	return account, nil
}

// waitRCS waits for the API's once-a-minute reload to build the gateway: the
// reload records the connection's health the first time it holds it.
func waitRCS(ctx context.Context, admin *pgxpool.Pool, account rcsAccount, within time.Duration) error {
	by := time.Now().Add(within)
	for {
		var health string
		var lastError *string
		if err := admin.QueryRow(ctx, `SELECT health_status, last_error FROM rcs_connections WHERE id = $1`,
			account.connection).Scan(&health, &lastError); err != nil {
			return err
		}
		switch health {
		case "ok":
			return nil
		case "error":
			return fmt.Errorf("the API could not build the trustsignal gateway: %v", deref(lastError))
		}
		if time.Now().After(by) {
			return fmt.Errorf("the API did not load the trustsignal connection within %s", within)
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

// closeRCS removes the run's route and connection; with none named it finds
// every load-test one by label.
func closeRCS(ctx context.Context, operator client, admin *pgxpool.Pool, account rcsAccount) error {
	routes := []string{account.route}
	if account.route == "" {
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
	if account.connection != uuid.Nil {
		_, err := admin.Exec(ctx, `DELETE FROM rcs_connections WHERE id = $1`, account.connection)
		errs = append(errs, err)
	} else {
		_, err := admin.Exec(ctx, `DELETE FROM rcs_connections WHERE label = $1`, rcsConnectionLabel)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// provisionRCSSender gives the tenant what an RCS campaign needs: an agent
// (created through the API, which needs the RCS corridor openRCS opened), its
// TRUSTSIGNAL launch approved with a bot id, an approved RCS sender carrying
// the agent, and an RCS template approved at the carrier. What an operator or
// the carrier approves is written in SQL, as the API tests do.
func provisionRCSSender(ctx context.Context, t *tenant, admin *pgxpool.Pool) error {
	var agent struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/rcs/agents", map[string]any{
		"displayName": "Load test RCS", "country": "IN", "useCase": "TRANSACTIONAL"}, &agent); err != nil {
		return err
	}
	suffix := strings.ReplaceAll(uuid.NewString()[:13], "-", "")
	if _, err := admin.Exec(ctx, `
		INSERT INTO rcs_agent_carrier_launches (agent_id, tenant_id, carrier, status, carrier_agent_id, submitted_at)
		VALUES ($1, $2, $3, 'approved', $4, now())`, agent.ID, t.ID, rcsCarrier, "lt-bot-"+suffix); err != nil {
		return fmt.Errorf("launch agent: %w", err)
	}
	if err := admin.QueryRow(ctx, `
		INSERT INTO sender_ids (tenant_id, header, channel, country, status, rcs_agent_id)
		VALUES ($1, 'LOADRCS', 'RCS', 'IN', 'approved', $2) RETURNING id`, t.ID, agent.ID).Scan(&t.Sender); err != nil {
		return fmt.Errorf("rcs sender: %w", err)
	}
	content, _ := json.Marshal(map[string]any{"kind": "text",
		"text": "Hi {{firstName}}, your order has shipped and arrives tomorrow.", "suggestions": []any{}})
	if err := admin.QueryRow(ctx, `
		INSERT INTO templates (tenant_id, sender_id, name, channel, country, variables, status, category,
		    rcs_content, carrier_vendor, carrier_template_id, carrier_status, carrier_submitted_at)
		VALUES ($1, $2, 'Load test RCS order update', 'RCS', 'IN', $3, 'approved', 'UTILITY',
		    $4, 'trustsignal', $5, 'approved', now()) RETURNING id`,
		t.ID, t.Sender, []string{"firstName"}, content, "lt-tpl-"+suffix).Scan(&t.Template); err != nil {
		return fmt.Errorf("rcs template: %w", err)
	}
	return nil
}
