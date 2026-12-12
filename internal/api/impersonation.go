package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/auth"
	gen "github.com/saeedafri/sms-be/internal/gen/api"
	"github.com/saeedafri/sms-be/internal/store"
)

// An admin operator signing in as a tenant's owner (contract phase 8D,
// startImpersonation and stopImpersonation). Mounted directly until the
// generated code catches up with the contract.
//
// The contract says no audit record is kept. The owner of this platform has
// since asked for one, so every start, stop and request made with the token
// is written to access_log; nothing the caller sees is different.
func (s *Server) mountImpersonationRoutes(r chi.Router) {
	r.Post("/v1/operator/tenants/{id}/impersonate", s.startImpersonation)
	r.Delete("/v1/operator/impersonation", s.stopImpersonation)
}

const impersonationLifetime = time.Hour

func (s *Server) startImpersonation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	operator, err := s.requireOperatorAdmin(ctx)
	switch {
	case errors.Is(err, errUnauthenticated):
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "Missing or invalid operator bearer token")
		return
	case err != nil:
		writeError(w, http.StatusForbidden, codeForbidden, "Your role does not have access to this.")
		return
	}
	tenantID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusNotFound, codeNotFound, "No such tenant.")
		return
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		writeOperationError(w, r, err)
		return
	}
	client := clientInfoFrom(ctx)
	started, err := store.StartImpersonation(ctx, s.DB, store.ImpersonationRequest{
		OperatorID: operator.OperatorID, TenantID: tenantID, TokenHash: hash,
		ExpiresAt: time.Now().Add(impersonationLifetime),
		Device:    client.Device, Browser: client.Browser, IP: client.IP,
		UserAgent: client.UserAgent, RequestID: middleware.GetReqID(ctx),
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "No such tenant.")
		return
	}
	if err != nil {
		writeOperationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": raw, "tenantId": tenantID, "tenantName": started.TenantName,
	})
}

func (s *Server) stopImpersonation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	operator, err := s.requireOperator(ctx)
	if err != nil {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "Missing or invalid operator bearer token")
		return
	}
	client := clientInfoFrom(ctx)
	if _, err := store.StopImpersonation(ctx, s.DB, operator.OperatorID, client.IP,
		client.UserAgent, middleware.GetReqID(ctx), "stopped by the operator"); err != nil {
		writeOperationError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// impersonationRefused holds the operations a support session may not
// perform: the list on Error.code forbidden_while_impersonating. Matched by
// chi itself, so a path reaches the same decision here as in the router.
var impersonationRefused = func() *chi.Mux {
	routes := chi.NewMux()
	ignore := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, route := range []string{
		"PATCH /v1/auth/password",
		"POST /v1/auth/mfa/enroll",
		"POST /v1/auth/mfa/enroll/confirm",
		"POST /v1/auth/mfa/disable",
		"POST /v1/compliance/acceptances",
		"PUT /v1/sso",
		"POST /v1/team/invite",
		"PATCH /v1/team/{id}",
		"DELETE /v1/team/{id}",
		"POST /v1/developer/api-keys",
		"POST /v1/developer/api-keys/{id}/rotate",
		"DELETE /v1/developer/api-keys/{id}",
		"POST /v1/developer/webhooks",
		"PATCH /v1/developer/webhooks/{id}",
		"DELETE /v1/developer/webhooks/{id}",
		"PUT /v1/developer/webhooks/{id}/integration",
		"POST /v1/developer/ip-allowlist",
		"DELETE /v1/developer/ip-allowlist/{id}",
		"PUT /v1/report-export/s3",
		"DELETE /v1/report-export/s3",
		"DELETE /v1/sessions/{id}",
		"POST /v1/reseller/clients",
		"PUT /v1/reseller/clients/{id}/grants",
	} {
		method, pattern, _ := strings.Cut(route, " ")
		routes.Method(method, pattern, ignore)
	}
	return routes
}()

// serveImpersonated runs a request made with an impersonation token: refused
// if it is on the list above, and recorded either way.
func (s *Server) serveImpersonated(w http.ResponseWriter, r *http.Request, next http.Handler,
	identity store.Identity) {

	wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
	// Deferred, so a request whose handler panics is recorded too: whatever
	// it changed before panicking, the operator did.
	defer func() {
		status := wrapped.Status()
		if status == 0 {
			status = http.StatusInternalServerError
		}
		route := r.URL.Path
		if pattern := chiRoutePattern(r); pattern != "" {
			route = pattern
		}
		operatorID, tenantID := identity.ImpersonatorID, identity.TenantID
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		s.recordAccess(ctx, store.AccessEvent{
			Event: "impersonation.request", ActorKind: "operator", ActorID: &operatorID,
			ActorEmail: identity.ImpersonatorEmail, TenantID: &tenantID, SubjectEmail: identity.Email,
			Detail: fmt.Sprintf("%s %s %d", r.Method, route, status),
		})
	}()
	// The path chi routes by: the escaped one when the request has it.
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	if impersonationRefused.Match(chi.NewRouteContext(), r.Method, path) {
		writeError(wrapped, http.StatusForbidden, "forbidden_while_impersonating",
			"A support session cannot change this. The account owner has to do it.")
		return
	}
	next.ServeHTTP(wrapped, r)
}

// recordAccess appends to access_log with this request's address, browser and
// id. It never fails the request: a sign-in is not refused because its record
// could not be written, and the failure is in the log instead.
func (s *Server) recordAccess(ctx context.Context, e store.AccessEvent) {
	if s.DB == nil {
		return
	}
	client := clientInfoFrom(ctx)
	e.ClientIP, e.UserAgent, e.RequestID = client.IP, client.UserAgent, middleware.GetReqID(ctx)
	if err := store.RecordAccess(ctx, s.DB, e); err != nil {
		s.Logger.Warn("access not recorded", "event", e.Event, "error", err)
	}
}

// meReply is Me with impersonatedBy, which the generated Me does not have
// yet. Present only on an impersonation session.
type meReply struct {
	gen.Me
	ImpersonatedBy *impersonatedBy `json:"impersonatedBy,omitempty"`
}

type impersonatedBy struct {
	OperatorName string `json:"operatorName"`
}

func meReplyFor(identity store.Identity) meReply {
	reply := meReply{Me: meResponse(identity)}
	if identity.Impersonated() {
		reply.ImpersonatedBy = &impersonatedBy{OperatorName: identity.ImpersonatorName}
	}
	return reply
}

func (m meReply) write(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(m)
}

func (m meReply) VisitGetMeResponse(w http.ResponseWriter) error        { return m.write(w) }
func (m meReply) VisitUpdateMeResponse(w http.ResponseWriter) error     { return m.write(w) }
func (m meReply) VisitUpdateTenantResponse(w http.ResponseWriter) error { return m.write(w) }

// recordSignInRefused records a refused sign-in. An address that matches an
// account is named; any other is not kept at all, not even hashed, because an
// unknown address is often a password typed into the wrong box.
func (s *Server) recordSignInRefused(ctx context.Context, kind, event, email, detail string,
	accountExists bool) {

	e := store.AccessEvent{Event: event, ActorKind: kind, Detail: detail}
	if accountExists {
		e.ActorEmail = email
	}
	s.recordAccess(ctx, e)
}

func failureDetail(reason string, locked bool) string {
	if locked {
		return reason + "; now locked"
	}
	return reason
}
