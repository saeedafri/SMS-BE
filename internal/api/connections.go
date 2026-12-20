package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	gen "github.com/saeedafri/sms-be/internal/gen/api"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/store"
)

// connectionResponse maps a stored bind to the contract's Connection.
//
// There is no password field here, and there is none on the contract's
// Connection schema either — not masked, not truncated, not present. The only
// thing a reader ever learns is when it was last set. Every response on these
// eight routes goes through this one function so there is a single place that
// could ever leak it, and it does not.
func (s *Server) connectionResponse(c store.Connection) gen.Connection {
	out := gen.Connection{
		Id:                      c.ID,
		Label:                   c.Label,
		Carrier:                 gen.CarrierId(c.Carrier),
		Environment:             gen.Environment(c.Environment),
		Host:                    c.Host,
		Port:                    c.Port,
		SystemId:                c.SystemID,
		SystemType:              c.SystemType,
		BindType:                gen.BindType(c.BindType),
		PasswordSetAt:           c.PasswordSetAt,
		MaxTps:                  c.MaxTps,
		WindowSize:              c.WindowSize,
		EnquireLinkSeconds:      c.EnquireLinkSeconds,
		ReconnectBackoffSeconds: c.ReconnectBackoffSeconds,
		Status:                  gen.ConnectionStatus(c.Status),
		Protocol:                effectiveProtocol(storedProtocol(c.Protocol), s.DLTChain),
		Health: gen.ConnectionHealth{
			Status:      gen.ConnectionHealthStatus(c.HealthStatus),
			LastBoundAt: c.LastBoundAt,
			LastError:   c.LastError,
		},
	}
	return out
}

// operatorForConnections resolves the operator, in the handler rather than only
// in middleware.
//
// These eight routes carry SMPP bind credentials for four carrier
// relationships. The handoff's own conclusion on the API-key finding was that a
// frontend gate stops a button being drawn, not a request being sent; the same
// reasoning applies one layer down, so the role is checked where the work
// happens.
func (s *Server) operatorForConnections(ctx context.Context) (store.OperatorIdentity, bool) {
	operator, err := s.requireOperator(ctx)
	if err != nil {
		return store.OperatorIdentity{}, false
	}
	return operator, true
}

func (s *Server) GetConnections(ctx context.Context, request gen.GetConnectionsRequestObject) (
	gen.GetConnectionsResponseObject, error) {

	if _, ok := s.operatorForConnections(ctx); !ok {
		return gen.GetConnections401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	var carrier, environment *string
	if request.Params.Carrier != nil {
		value := string(*request.Params.Carrier)
		carrier = &value
	}
	if request.Params.Environment != nil {
		value := string(*request.Params.Environment)
		environment = &value
	}
	connections, err := store.ListConnections(ctx, s.operatorPool(), carrier, environment)
	if err != nil {
		return nil, err
	}
	out := make([]gen.Connection, 0, len(connections))
	for _, connection := range connections {
		out = append(out, s.connectionResponse(connection))
	}
	return gen.GetConnections200JSONResponse{Connections: out}, nil
}

func (s *Server) GetConnection(ctx context.Context, request gen.GetConnectionRequestObject) (
	gen.GetConnectionResponseObject, error) {

	if _, ok := s.operatorForConnections(ctx); !ok {
		return gen.GetConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.GetConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	connection, err := store.GetConnection(ctx, s.operatorPool(), id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.GetConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if err != nil {
		return nil, err
	}
	return gen.GetConnection200JSONResponse(s.connectionResponse(connection)), nil
}

func (s *Server) CreateConnection(ctx context.Context, request gen.CreateConnectionRequestObject) (
	gen.CreateConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.CreateConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	body := request.Body
	if body == nil {
		return gen.CreateConnection422JSONResponse(
			errorBody(codeValidation, "A connection body is required.")), nil
	}
	if refusal := validateConnectionShape(string(body.Carrier), string(body.Environment),
		string(body.BindType), body.Port, body.MaxTps); refusal != "" {
		return gen.CreateConnection422JSONResponse(errorBody(codeValidation, refusal)), nil
	}

	raw, present := bodyValue(ctx, "protocol")
	protocol, field, refusal := mergeProtocol(nil, raw, present, s.DLTChain)
	if field != "" {
		return gen.CreateConnection422JSONResponse(errorBody(codeValidation, refusal)), nil
	}

	// Encrypted here, never hashed: the plaintext has to be presentable to the
	// operator's gateway on every bind. Without a key configured this refuses
	// rather than storing it readable.
	sealed, err := s.Secrets.Encrypt(*body.Password)
	if errors.Is(err, secrets.ErrNoKey) {
		return gen.CreateConnection422JSONResponse(errorBody(codeValidation,
			"This deployment has no connection encryption key, so a bind password "+
				"cannot be stored. Set CONNECTION_ENCRYPTION_KEY.")), nil
	}
	if err != nil {
		return nil, err
	}

	// Fields assigned explicitly, never spread. A create that copied the whole
	// body while its update sibling assigned each field is the asymmetry that
	// shipped last time.
	now := time.Now().UTC()
	connection := store.Connection{
		Label:                   body.Label,
		Carrier:                 string(body.Carrier),
		Environment:             string(body.Environment),
		Host:                    body.Host,
		Port:                    body.Port,
		SystemID:                body.SystemId,
		SystemType:              body.SystemType,
		BindType:                string(body.BindType),
		PasswordEncrypted:       &sealed,
		PasswordSetAt:           &now,
		MaxTps:                  body.MaxTps,
		WindowSize:              intOrDefault(body.WindowSize, 10),
		EnquireLinkSeconds:      intOrDefault(body.EnquireLinkSeconds, 30),
		ReconnectBackoffSeconds: intOrDefault(body.ReconnectBackoffSeconds, 5),
		Protocol:                protocol,
	}
	created, err := store.CreateConnection(ctx, s.operatorPool(), connection)
	if errors.Is(err, store.ErrConflict) {
		return gen.CreateConnection409JSONResponse(errorBody(codeConflict,
			"This system id already has a session with that label on this host and environment. Give each session of an account its own label.")), nil
	}
	if err != nil {
		return nil, err
	}
	// The detail names the bind, never its password.
	s.recordConnectionAction(ctx, operator, "connection.create", created,
		fmt.Sprintf("Created the %s %s bind %q", created.Carrier, created.Environment, created.Label))
	return gen.CreateConnection201JSONResponse(s.connectionResponse(created)), nil
}

func (s *Server) UpdateConnection(ctx context.Context, request gen.UpdateConnectionRequestObject) (
	gen.UpdateConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.UpdateConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.UpdateConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	body := request.Body
	if body == nil {
		return gen.UpdateConnection422JSONResponse(
			errorBody(codeValidation, "A connection body is required.")), nil
	}

	patch := store.ConnectionPatch{
		Label: body.Label, Host: body.Host, Port: body.Port,
		SystemID: body.SystemId, SystemType: body.SystemType,
		MaxTps: body.MaxTps, WindowSize: body.WindowSize,
		EnquireLinkSeconds:      body.EnquireLinkSeconds,
		ReconnectBackoffSeconds: body.ReconnectBackoffSeconds,
	}
	if body.Carrier != nil {
		value := string(*body.Carrier)
		if !operatorName.MatchString(value) {
			return gen.UpdateConnection422JSONResponse(
				errorBody(codeValidation, operatorNameMessage)), nil
		}
		patch.Carrier = &value
	}
	if body.Environment != nil {
		value := string(*body.Environment)
		if !oneOf(value, validEnvironments) {
			return gen.UpdateConnection422JSONResponse(
				errorBody(codeValidation, enumMessage("environment", validEnvironments))), nil
		}
		patch.Environment = &value
	}
	if body.BindType != nil {
		value := string(*body.BindType)
		if !oneOf(value, validBindTypes) {
			return gen.UpdateConnection422JSONResponse(
				errorBody(codeValidation, enumMessage("bindType", validBindTypes))), nil
		}
		patch.BindType = &value
	}
	if body.Port != nil && (*body.Port <= 0 || *body.Port > 65535) {
		return gen.UpdateConnection422JSONResponse(
			errorBody(codeValidation, "port must be between 1 and 65535.")), nil
	}
	if body.MaxTps != nil && *body.MaxTps <= 0 {
		return gen.UpdateConnection422JSONResponse(
			errorBody(codeValidation, "maxTps must be greater than zero.")), nil
	}
	// The protocol is merged with what is stored and the whole result validated
	// before anything is written, so a refused request changes nothing.
	if raw, present := bodyValue(ctx, "protocol"); present {
		current, err := store.GetConnection(ctx, s.operatorPool(), id)
		if errors.Is(err, store.ErrNotFound) {
			return gen.UpdateConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
		}
		if err != nil {
			return nil, err
		}
		merged, field, refusal := mergeProtocol(current.Protocol, raw, true, s.DLTChain)
		if field != "" {
			return gen.UpdateConnection422JSONResponse(errorBody(codeValidation, refusal)), nil
		}
		patch.Protocol = merged
	}

	// Omitting password leaves the stored one untouched; supplying it replaces
	// it and moves passwordSetAt.
	if body.Password != nil {
		sealed, err := s.Secrets.Encrypt(*body.Password)
		if errors.Is(err, secrets.ErrNoKey) {
			return gen.UpdateConnection422JSONResponse(errorBody(codeValidation,
				"This deployment has no connection encryption key, so a bind password "+
					"cannot be stored. Set CONNECTION_ENCRYPTION_KEY.")), nil
		}
		if err != nil {
			return nil, err
		}
		patch.PasswordEncrypted = &sealed
	}

	updated, err := store.UpdateConnection(ctx, s.operatorPool(), id, patch)
	if errors.Is(err, store.ErrNotFound) {
		return gen.UpdateConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if errors.Is(err, store.ErrConflict) {
		return gen.UpdateConnection409JSONResponse(errorBody(codeConflict,
			"This system id already has a session with that label on this host and environment. Give each session of an account its own label.")), nil
	}
	if err != nil {
		return nil, err
	}
	s.recordConnectionAction(ctx, operator, "connection.update", updated,
		fmt.Sprintf("Updated the %s %s bind %q", updated.Carrier, updated.Environment, updated.Label))
	return gen.UpdateConnection200JSONResponse(s.connectionResponse(updated)), nil
}

func (s *Server) EnableConnection(ctx context.Context, request gen.EnableConnectionRequestObject) (
	gen.EnableConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.EnableConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.EnableConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	current, err := store.GetConnection(ctx, s.operatorPool(), id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.EnableConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if err != nil {
		return nil, err
	}
	if current.Status == "active" {
		return gen.EnableConnection422JSONResponse(
			errorBody(codeValidation, "That connection is already active.")), nil
	}
	// A bind with no password cannot bind, so enabling it would put a corridor
	// on a path that fails on first use.
	if current.PasswordSetAt == nil {
		return gen.EnableConnection422JSONResponse(errorBody(codeValidation,
			"Set a bind password before enabling this connection.")), nil
	}
	updated, err := store.SetConnectionStatus(ctx, s.operatorPool(), id, "active")
	if err != nil {
		return nil, err
	}
	s.recordConnectionAction(ctx, operator, "connection.enable", updated,
		fmt.Sprintf("Enabled the %s %s bind %q", updated.Carrier, updated.Environment, updated.Label))
	return gen.EnableConnection200JSONResponse(s.connectionResponse(updated)), nil
}

func (s *Server) DisableConnection(ctx context.Context, request gen.DisableConnectionRequestObject) (
	gen.DisableConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.DisableConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.DisableConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	current, err := store.GetConnection(ctx, s.operatorPool(), id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.DisableConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if err != nil {
		return nil, err
	}
	if current.Status == "disabled" {
		return gen.DisableConnection422JSONResponse(
			errorBody(codeValidation, "That connection is already disabled.")), nil
	}
	updated, err := store.SetConnectionStatus(ctx, s.operatorPool(), id, "disabled")
	if err != nil {
		return nil, err
	}
	// Corridors pointing here are left alone deliberately: they stay defined and
	// fall through to the next priority rather than being silently unwired.
	carrying, err := store.CountRoutesUsingConnection(ctx, s.operatorPool(), id)
	if err != nil {
		return nil, err
	}
	s.recordConnectionAction(ctx, operator, "connection.disable", updated,
		fmt.Sprintf("Disabled the %s %s bind %q; %d corridor(s) now fall through to the next priority",
			updated.Carrier, updated.Environment, updated.Label, carrying))
	return gen.DisableConnection200JSONResponse(s.connectionResponse(updated)), nil
}

func (s *Server) DeleteConnection(ctx context.Context, request gen.DeleteConnectionRequestObject) (
	gen.DeleteConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.DeleteConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.DeleteConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	current, err := store.GetConnection(ctx, s.operatorPool(), id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.DeleteConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if err != nil {
		return nil, err
	}
	if current.Status == "active" {
		return gen.DeleteConnection422JSONResponse(errorBody(codeValidation,
			"Disable this connection before deleting it.")), nil
	}
	// Referencing corridors are not nulled out as a side effect: the operator
	// repoints them deliberately, or they would silently stop carrying traffic.
	carrying, err := store.CountRoutesUsingConnection(ctx, s.operatorPool(), id)
	if err != nil {
		return nil, err
	}
	if carrying > 0 {
		return gen.DeleteConnection409JSONResponse(errorBody(codeConflict,
			fmt.Sprintf("%d route(s) still use this connection. Repoint them first.", carrying))), nil
	}
	if err := store.DeleteConnection(ctx, s.operatorPool(), id); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return gen.DeleteConnection409JSONResponse(errorBody(codeConflict,
				"Routes still use this connection. Repoint them first.")), nil
		}
		if errors.Is(err, store.ErrNotFound) {
			return gen.DeleteConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
		}
		return nil, err
	}
	s.recordConnectionAction(ctx, operator, "connection.delete", current,
		fmt.Sprintf("Deleted the %s %s bind %q", current.Carrier, current.Environment, current.Label))
	return gen.DeleteConnection204Response{}, nil
}

func (s *Server) TestConnection(ctx context.Context, request gen.TestConnectionRequestObject) (
	gen.TestConnectionResponseObject, error) {

	operator, ok := s.operatorForConnections(ctx)
	if !ok {
		return gen.TestConnection401JSONResponse(
			errorBody(codeUnauthenticated, "Sign in to the operator console.")), nil
	}
	id, valid := parsePathID(request.Id)
	if !valid {
		return gen.TestConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	current, err := store.GetConnection(ctx, s.operatorPool(), id)
	if errors.Is(err, store.ErrNotFound) {
		return gen.TestConnection404JSONResponse(errorBody(codeNotFound, "No such connection.")), nil
	}
	if err != nil {
		return nil, err
	}

	// A real bind and unbind. It must never change status: proving a bind works
	// and putting live traffic on it stay two separate decisions.
	result, health, lastError := s.probeConnection(ctx, current)
	boundAt := (*time.Time)(nil)
	if health == "bound" {
		now := time.Now().UTC()
		boundAt = &now
	}
	if err := store.RecordConnectionHealth(ctx, s.operatorPool(), id, health, lastError, boundAt); err != nil {
		return nil, err
	}
	s.recordConnectionAction(ctx, operator, "connection.test", current,
		fmt.Sprintf("Tested the %s %s bind %q: %s",
			current.Carrier, current.Environment, current.Label, health))
	return gen.TestConnection200JSONResponse(result), nil
}

// recordConnectionAction writes the audit row. The detail never contains a
// password, and no caller passes one.
func (s *Server) recordConnectionAction(ctx context.Context, operator store.OperatorIdentity,
	action string, connection store.Connection, detail string) {

	if err := store.RecordOperatorAction(ctx, s.DB, operator.Email, action,
		nil, "", connection.Label, detail); err != nil {
		s.Logger.Error("connection audit not recorded",
			"action", action, "connection", connection.ID, "error", err)
	}
}

func intOrDefault(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
}

func validateConnectionShape(carrier, environment, bindType string, port, maxTps int) string {
	switch {
	case !operatorName.MatchString(carrier):
		return operatorNameMessage
	case !oneOf(environment, validEnvironments):
		return enumMessage("environment", validEnvironments)
	case !oneOf(bindType, validBindTypes):
		return enumMessage("bindType", validBindTypes)
	case port <= 0 || port > 65535:
		return "port must be between 1 and 65535."
	case maxTps <= 0:
		return "maxTps must be greater than zero."
	}
	return ""
}

// probeConnection binds to the operator with the stored credentials and unbinds.
//
// A real bind, not a TCP dial: "bound" in the console means the operator
// accepted this system id and password, which is the thing that has to be true
// before live traffic can go over it. It never changes status — proving a bind
// works and putting traffic on it stay two separate decisions.
func (s *Server) probeConnection(ctx context.Context, c store.Connection) (
	gen.ConnectionTestResult, string, *string) {

	// A connection already bound for live traffic is reported as it is, not
	// probed: a second session under the same system_id can be refused by an
	// operator that allows one or two, or can drop the live bind.
	if s.SMPP != nil {
		if health, _, ok := s.SMPP.BindHealth(c.ID.String()); ok {
			status, detail := "bound", health.Detail
			var lastError *string
			if !health.Healthy {
				status, lastError = "error", &detail
			}
			return gen.ConnectionTestResult{Ok: health.Healthy, Message: "Live bind: " + detail,
				Status: gen.ConnectionHealthStatus(status), TestedAt: time.Now().UTC()}, status, lastError
		}
	}
	config, err := s.smppConfig(c)
	if err == nil {
		err = connector.ProbeSMPP(ctx, config)
	}
	if err != nil {
		// The operator reads this, so it names the address and the failure
		// without leaking anything about the credential.
		reason := fmt.Sprintf("Could not bind to %s: %v", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), err)
		return gen.ConnectionTestResult{Ok: false, Message: reason,
			Status: gen.ConnectionHealthStatus("error"), TestedAt: time.Now().UTC()}, "error", &reason
	}
	message := fmt.Sprintf("Bound to %s as %s and unbound again.", config.Addr, c.SystemID)
	return gen.ConnectionTestResult{Ok: true, Message: message,
		Status: gen.ConnectionHealthStatus("bound"), TestedAt: time.Now().UTC()}, "bound", nil
}

// smppConfig turns a stored connection into a bind, decrypting the password.
func (s *Server) smppConfig(c store.Connection) (connector.SMPPConfig, error) {
	if c.PasswordEncrypted == nil || s.Secrets == nil {
		return connector.SMPPConfig{}, errors.New("no bind password is stored for this connection")
	}
	password, err := s.Secrets.Decrypt(*c.PasswordEncrypted)
	if err != nil {
		return connector.SMPPConfig{}, errors.New("the stored bind password could not be decrypted")
	}
	systemType := ""
	if c.SystemType != nil {
		systemType = *c.SystemType
	}
	return connector.SMPPConfig{
		ConnectionID: c.ID.String(), Carrier: c.Carrier,
		Addr:     connector.SMPPAddr(c.Host, c.Port),
		SystemID: c.SystemID, Password: password, SystemType: systemType,
		BindType: c.BindType,
		MaxTPS:   c.MaxTps, WindowSize: c.WindowSize,
		EnquireLink: time.Duration(c.EnquireLinkSeconds) * time.Second,
		Rebind:      time.Duration(c.ReconnectBackoffSeconds) * time.Second,
		Protocol:    wireProtocol(effectiveProtocol(storedProtocol(c.Protocol), s.DLTChain)),
	}, nil
}

// ReloadSMPPBinds brings the live operator binds in line with the console:
// every ACTIVE connection in this deployment's environment is bound, anything
// else is unbound. Run at startup and then every minute, so enabling a
// connection puts traffic on it within a minute and a dropped dial is retried.
func (s *Server) ReloadSMPPBinds(ctx context.Context) error {
	if s.SMPP == nil {
		return nil
	}
	environment := s.SMPPEnvironment
	connections, err := store.ListConnections(ctx, s.operatorPool(), nil, &environment)
	if err != nil {
		return err
	}
	wanted := map[string]connector.SMPPConfig{}
	for _, c := range connections {
		if c.Status != "active" {
			continue
		}
		config, err := s.smppConfig(c)
		if err != nil {
			reason := err.Error()
			_ = store.RecordConnectionHealth(ctx, s.operatorPool(), c.ID, "error", &reason, nil)
			continue
		}
		wanted[c.ID.String()] = config
	}

	events := connector.SMPPEvents{
		// Kept on disk, then answered: see sending.ReceiptLog.
		ReportAck: s.logReceipt(),
		Report: func(report connector.DeliveryReport) {
			// Queued, not settled here: this runs on the bind's read loop, and
			// the submit responses behind it wait for it to return.
			if s.Settler != nil {
				s.Settler.Receipt(report.Carrier, report)
				return
			}
			settleCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.sendingService(settleCtx).SettleCarrierReport(settleCtx, report); err != nil && s.Logger != nil {
				s.Logger.Error("delivery receipt not settled", "carrier_ref", report.CarrierRef, "error", err)
			}
		},
		// Queued, not applied here: this runs on the bind's read loop, and every
		// submit_sm_resp behind it waits. Applied one by one in place, a burst of
		// late answers made more answers late until the API path collapsed.
		LateSubmit: s.queueLateSubmit,
		// Off the read loop: filing a reply is several queries, and receipts
		// queue behind whatever runs here.
		Inbound: func(in connector.InboundSMS) { go s.receiveInboundSMS(in) },
	}
	previous := s.SMPP.BoundIDs()
	// Configured means this environment has connection rows at all, in any
	// status. It decides whether the sandbox may serve SMS, so it comes from the
	// table, never from whether a dial happened to work.
	dials := s.SMPP.Sync(wanted, events, len(connections) > 0)

	// Health is written for every connection this pass touched, from what the
	// bind is doing now: a bind that dropped since the last pass, or keeps
	// failing to rebind, must not stay green on the console.
	for _, c := range connections {
		id := c.ID.String()
		if _, isWanted := wanted[id]; !isWanted {
			continue
		}
		health, boundAt, held := s.SMPP.BindHealth(id)
		switch {
		case held && health.Healthy:
			_ = store.RecordConnectionHealth(ctx, s.operatorPool(), c.ID, "bound", nil, &boundAt)
		case dials[id] != nil:
			reason := dials[id].Error()
			_ = store.RecordConnectionHealth(ctx, s.operatorPool(), c.ID, "error", &reason, nil)
		default:
			reason := health.Detail
			_ = store.RecordConnectionHealth(ctx, s.operatorPool(), c.ID, "error", &reason, nil)
		}
	}
	for _, id := range previous {
		if _, isWanted := wanted[id]; isWanted {
			continue
		}
		if connectionID, err := uuid.Parse(id); err == nil {
			_ = store.RecordConnectionHealth(ctx, s.operatorPool(), connectionID, "unbound", nil, nil)
		}
	}
	return nil
}

// logReceipt is the bind's receipt handler when there is a receipt log, nil
// when there is none.
func (s *Server) logReceipt() func(connector.DeliveryReport, func()) {
	if s.Receipts == nil {
		return nil
	}
	return func(report connector.DeliveryReport, ack func()) {
		s.Receipts.Append(report.Carrier, report, ack)
	}
}

// smppBootTimeout bounds the first reload, which runs before the server takes
// traffic.
const smppBootTimeout = 30 * time.Second

// BootSMPP runs the first reload before the server takes any traffic, so the
// minute after every deploy is never a minute in which SMS reaches the sandbox.
// If the configuration cannot be read, SMS is refused until a later reload
// succeeds: a deployment that cannot read its configuration must not decide it
// has none. It returns the line to log.
func (s *Server) BootSMPP(ctx context.Context) string {
	if s.SMPP == nil {
		return "smpp binds at boot: no router"
	}
	bootCtx, cancel := context.WithTimeout(ctx, smppBootTimeout)
	defer cancel()
	if err := s.ReloadSMPPBinds(bootCtx); err != nil {
		s.SMPP.FailClosed()
		return fmt.Sprintf("smpp binds at boot: configured=unknown, failing closed: %v", err)
	}
	bound, failed := 0, 0
	for _, id := range s.SMPP.BoundIDs() {
		if health, _, _ := s.SMPP.BindHealth(id); health.Healthy {
			bound++
		} else {
			failed++
		}
	}
	return fmt.Sprintf("smpp binds at boot: configured=%t bound=%d failed=%d",
		s.SMPP.Configured(), bound, failed)
}

// lateSubmitQueue holds late submit outcomes until a batch applies them. Large
// enough for several seconds of a full bind set's answers; when it is full the
// read loop waits rather than drop one, since a dropped acceptance would later
// be expired and refunded while the operator delivers it.
const lateSubmitQueue = 65_536

// Late outcomes are applied in batches of up to lateSubmitBatch, or whatever
// has gathered after lateSubmitWait.
const (
	lateSubmitBatch = 500
	lateSubmitWait  = 20 * time.Millisecond
)

func (s *Server) queueLateSubmit(late connector.LateSubmit) {
	s.lateOnce.Do(func() {
		s.lateSubmits = make(chan connector.LateSubmit, lateSubmitQueue)
		go s.applyLateSubmits(s.lateSubmits)
	})
	s.lateSubmits <- late
}

func (s *Server) applyLateSubmits(queue <-chan connector.LateSubmit) {
	for first := range queue {
		batch := []connector.LateSubmit{first}
		timer := time.NewTimer(lateSubmitWait)
	gather:
		for len(batch) < lateSubmitBatch {
			select {
			case late := <-queue:
				batch = append(batch, late)
			case <-timer.C:
				break gather
			}
		}
		timer.Stop()
		// Retried, never dropped, while ClickHouse is away or the apply
		// panics: a dropped acceptance is a delivered message that is later
		// expired and refunded.
		for attempt := 1; ; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err := s.applyLateBatch(ctx, batch)
			cancel()
			if err == nil || !errors.Is(err, errLateRetry) {
				if err != nil && s.Logger != nil {
					s.Logger.Error("late submit outcomes not applied", "outcomes", len(batch),
						"first_message", batch[0].MessageID, "error", err)
				}
				break
			}
			if s.Logger != nil {
				s.Logger.Warn("late submit outcomes waiting to be applied", "outcomes", len(batch),
					"attempt", attempt, "error", err)
			}
			time.Sleep(lateRetryDelay(attempt))
		}
	}
}

// errLateRetry marks a batch that could not be applied at all and must be
// tried again: no send path (ClickHouse unreachable) or a panic.
var errLateRetry = errors.New("late submit outcomes not applied yet")

// applyLateBatch applies one batch of late outcomes.
//
// The service is nil whenever ClickHouse cannot be dialled. This used to call
// straight through it, so the first late submit_sm_resp after a ClickHouse
// blip dereferenced nil in a goroutine with no recover and took the whole
// control-api down — API, binds and settlement — crash-looping for as long as
// ClickHouse stayed away (review-sendpath-money finding 1). A panic in the
// apply itself is recovered for the same reason: one bad outcome must not
// end the process, nor the loop that applies every later one.
func (s *Server) applyLateBatch(ctx context.Context, batch []connector.LateSubmit) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: apply panicked: %v\n%s", errLateRetry, r, debug.Stack())
		}
	}()
	service := s.rawSendingService(ctx)
	if service == nil {
		return fmt.Errorf("%w: %w", errLateRetry, errClickHouseUnavailable)
	}
	return service.ApplyLateSubmits(ctx, batch)
}

// lateRetryDelay backs off from 200 ms to 30 s: quick enough that a blip
// costs little, slow enough that an outage is not a dial storm.
func lateRetryDelay(attempt int) time.Duration {
	delay := 200 * time.Millisecond
	for i := 1; i < attempt && delay < 30*time.Second; i++ {
		delay *= 2
	}
	return min(delay, 30*time.Second)
}
