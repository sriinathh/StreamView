package saas

import (
	"errors"
	"io"
	"net/http"

	"github.com/sriinathh/streamview/internal/tenant"
)

// MountBilling registers all billing, profile and admin routes onto the public and authenticated muxes.
func (h *HTTPHandler) MountBilling(publicMux *http.ServeMux, authMux *http.ServeMux) {
	// Public routes
	publicMux.HandleFunc("GET /api/v1/billing/plans", h.ListPlans)
	publicMux.HandleFunc("POST /api/v1/billing/webhook", h.RazorpayWebhook)

	// Authenticated routes
	authMux.HandleFunc("GET /api/v1/billing/plans", h.ListPlans)
	authMux.HandleFunc("GET /api/v1/billing/subscription", h.GetSubscription)
	authMux.HandleFunc("POST /api/v1/billing/subscribe", h.Subscribe)
	authMux.HandleFunc("POST /api/v1/billing/verify", h.VerifyPayment)
	authMux.HandleFunc("POST /api/v1/billing/cancel", h.CancelSubscription)
	authMux.HandleFunc("GET /api/v1/billing/transactions", h.ListTransactions)

	// API Keys and Profile
	authMux.HandleFunc("GET /api/v1/account/api-keys", h.ListAPIKeys)
	authMux.HandleFunc("POST /api/v1/account/api-keys", h.CreateAPIKey)
	authMux.HandleFunc("DELETE /api/v1/account/api-keys/{id}", h.RevokeAPIKey)
	authMux.HandleFunc("PUT /api/v1/account/profile", h.UpdateProfile)

	// Super Admin endpoints (require is_super_admin)
	authMux.HandleFunc("GET /api/v1/admin/stats", h.AdminGetStats)
	authMux.HandleFunc("GET /api/v1/admin/workspaces", h.AdminListWorkspaces)
	authMux.HandleFunc("POST /api/v1/admin/workspaces/{id}/plan", h.AdminSetPlan)
	authMux.HandleFunc("GET /api/v1/admin/transactions", h.AdminListTransactions)
}

func (h *HTTPHandler) ListPlans(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusOK, []SubscriptionPlan{})
		return
	}
	plans, err := h.billing.ListPlans(r.Context())
	if err != nil {
		h.serverError(w, "failed to list plans", err)
		return
	}
	writeJSON(w, http.StatusOK, plans)
}

func (h *HTTPHandler) GetSubscription(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	sub, err := h.billing.GetWorkspaceSubscription(r.Context(), identity.WorkspaceID)
	if err != nil {
		h.serverError(w, "failed to get subscription", err)
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (h *HTTPHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var req struct {
		PlanID string `json:"plan_id"`
		Cycle  string `json:"cycle"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	order, err := h.billing.CreateSubscriptionOrder(r.Context(), identity.WorkspaceID, identity.UserID, req.PlanID, req.Cycle)
	if errors.Is(err, ErrPlanNotFound) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		h.serverError(w, "failed to create subscription order", err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *HTTPHandler) VerifyPayment(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var req struct {
		PaymentID string `json:"payment_id"`
		OrderID   string `json:"order_id"`
		Signature string `json:"signature"`
		PlanID    string `json:"plan_id"`
		Cycle     string `json:"cycle"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	sub, err := h.billing.VerifyPayment(r.Context(), identity.WorkspaceID, req.PaymentID, req.OrderID, req.Signature, req.PlanID, req.Cycle)
	if errors.Is(err, ErrInvalidSignature) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payment signature verification failed"})
		return
	}
	if err != nil {
		h.serverError(w, "failed to verify payment", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":      "payment verified and subscription activated",
		"subscription": sub,
	})
}

func (h *HTTPHandler) CancelSubscription(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	if err := h.billing.CancelSubscription(r.Context(), identity.WorkspaceID); err != nil {
		h.serverError(w, "failed to cancel subscription", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "subscription will cancel at the end of the current billing period"})
}

func (h *HTTPHandler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusOK, []PaymentTransaction{})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	items, err := h.billing.ListTransactions(r.Context(), identity.WorkspaceID)
	if err != nil {
		h.serverError(w, "failed to load transactions", err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *HTTPHandler) RazorpayWebhook(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	signature := r.Header.Get("X-Razorpay-Signature")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read webhook payload"})
		return
	}
	if err := h.billing.HandleWebhook(r.Context(), body, signature); err != nil {
		if errors.Is(err, ErrInvalidSignature) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid webhook signature"})
			return
		}
		h.serverError(w, "webhook processing failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

func (h *HTTPHandler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusOK, []APIKeyItem{})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	keys, err := h.billing.ListAPIKeys(r.Context(), identity.WorkspaceID)
	if err != nil {
		h.serverError(w, "failed to list api keys", err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (h *HTTPHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	key, err := h.billing.CreateAPIKey(r.Context(), identity.WorkspaceID, identity.UserID, req.Name)
	if err != nil {
		h.serverError(w, "failed to create api key", err)
		return
	}
	writeJSON(w, http.StatusCreated, key)
}

func (h *HTTPHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	keyID := r.PathValue("id")
	if keyID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key id is required"})
		return
	}
	if err := h.billing.RevokeAPIKey(r.Context(), identity.WorkspaceID, keyID); err != nil {
		h.serverError(w, "failed to revoke api key", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "api key revoked"})
}

func (h *HTTPHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "billing service unavailable"})
		return
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	var req struct {
		FullName    string `json:"full_name"`
		CompanyName string `json:"company_name"`
		Website     string `json:"website"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.billing.UpdateProfile(r.Context(), identity.UserID, identity.WorkspaceID, req.FullName, req.CompanyName, req.Website); err != nil {
		h.serverError(w, "failed to update profile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "profile updated successfully"})
}

func (h *HTTPHandler) checkSuperAdmin(r *http.Request) bool {
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		return false
	}
	var isSuper bool
	err := h.auth.db.QueryRowContext(r.Context(), `SELECT is_super_admin FROM users WHERE id = $1`, identity.UserID).Scan(&isSuper)
	return err == nil && isSuper
}

func (h *HTTPHandler) AdminGetStats(w http.ResponseWriter, r *http.Request) {
	if !h.checkSuperAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "super admin privilege required"})
		return
	}
	stats, err := h.billing.GetAdminStats(r.Context())
	if err != nil {
		h.serverError(w, "failed to load admin stats", err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *HTTPHandler) AdminListWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !h.checkSuperAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "super admin privilege required"})
		return
	}
	list, err := h.billing.ListAdminWorkspaces(r.Context())
	if err != nil {
		h.serverError(w, "failed to list workspaces", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *HTTPHandler) AdminSetPlan(w http.ResponseWriter, r *http.Request) {
	if !h.checkSuperAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "super admin privilege required"})
		return
	}
	workspaceID := r.PathValue("id")
	if workspaceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace id required"})
		return
	}
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.billing.AdminSetWorkspacePlan(r.Context(), workspaceID, req.PlanID); err != nil {
		if errors.Is(err, ErrPlanNotFound) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.serverError(w, "failed to set workspace plan", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "workspace plan updated"})
}

func (h *HTTPHandler) AdminListTransactions(w http.ResponseWriter, r *http.Request) {
	if !h.checkSuperAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "super admin privilege required"})
		return
	}
	items, err := h.billing.ListAdminTransactions(r.Context())
	if err != nil {
		h.serverError(w, "failed to load admin transactions", err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// CheckQuota validates if tenant can create an entity.
func (h *HTTPHandler) CheckQuota(r *http.Request, resource string) error {
	if h.billing == nil {
		return nil
	}
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		return nil
	}
	return h.billing.CheckQuota(r.Context(), identity.WorkspaceID, resource)
}
