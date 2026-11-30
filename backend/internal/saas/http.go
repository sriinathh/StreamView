package saas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"log/slog"

	"github.com/sriinathh/streamview/internal/tenant"
)

type HTTPHandler struct {
	auth          *AuthService
	billing       *BillingService
	authenticator SessionAuthenticator
	environment   string
	logger        *slog.Logger
	cleanupMu     sync.Mutex
	lastCleanup   time.Time
}

type SessionAuthenticator interface {
	Authenticate(context.Context, string) (tenant.Identity, error)
}

func NewHTTPHandler(auth *AuthService, environment string, logger *slog.Logger) *HTTPHandler {
	return &HTTPHandler{auth: auth, authenticator: auth, environment: environment, logger: logger}
}

func (h *HTTPHandler) SetBilling(billing *BillingService) {
	h.billing = billing
}

func (h *HTTPHandler) Billing() *BillingService {
	return h.billing
}

func (h *HTTPHandler) Mount(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", h.Register)
	mux.HandleFunc("POST /api/v1/auth/verify-email", h.VerifyEmail)
	mux.HandleFunc("POST /api/v1/auth/resend-verification", h.ResendVerification)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.Logout)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.Refresh)
	mux.HandleFunc("POST /api/v1/auth/forgot-password", h.ForgotPassword)
	mux.HandleFunc("POST /api/v1/auth/reset-password", h.ResetPassword)
}

func (h *HTTPHandler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.authenticator == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication service unavailable"})
			return
		}
		token := ""
		if cookie, err := r.Cookie(AccessCookieName()); err == nil {
			token = cookie.Value
		}
		if token == "" {
			token = strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		}
		identity, err := h.authenticator.Authenticate(r.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidSession) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
				return
			}
			if h.logger != nil {
				h.logger.Error("session authentication failed", "error", err, "path", r.URL.Path)
			}
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication service unavailable"})
			return
		}
		ctx := tenant.WithIdentity(r.Context(), identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *HTTPHandler) RequireRoles(next http.Handler, roles ...string) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := tenant.FromContext(r.Context())
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if _, ok := allowed[identity.Role]; !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient workspace role"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *HTTPHandler) Register(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "register", 5, time.Hour) {
		return
	}
	var req struct {
		FullName        string `json:"full_name"`
		CompanyName     string `json:"company_name"`
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
		WorkspaceName   string `json:"workspace_name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if req.ConfirmPassword != "" && req.ConfirmPassword != req.Password {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passwords do not match"})
		return
	}
	workspace := strings.TrimSpace(req.WorkspaceName)
	if workspace == "" {
		workspace = strings.TrimSpace(req.CompanyName)
	}
	code, err := h.auth.RegisterWithDetails(r.Context(), req.FullName, req.Email, req.Password, workspace)
	if errors.Is(err, ErrInvalidInput) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide a valid email, password of at least 12 characters, and workspace or company name"})
		return
	}
	if errors.Is(err, ErrAccountExists) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "an account with this email already exists"})
		return
	}
	if err != nil {
		h.serverError(w, "registration failed", err)
		return
	}
	response := map[string]any{"message": "account created; verify your email to continue"}
	if code != "" {
		response["development_otp"] = code
		response["development_only"] = true
	}
	writeJSON(w, http.StatusAccepted, response)
}

func (h *HTTPHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "verify-email", 10, time.Hour) {
		return
	}
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.auth.VerifyEmail(r.Context(), req.Email, req.Code); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.serverError(w, "email verification failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "email verified"})
}

func (h *HTTPHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "resend-verification", 5, time.Hour) {
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	code, err := h.auth.ResendVerification(r.Context(), req.Email)
	if err != nil {
		h.serverError(w, "verification message request failed", err)
		return
	}
	response := map[string]any{"message": "if the account needs verification, a code has been sent"}
	if code != "" {
		response["development_otp"] = code
		response["development_only"] = true
	}
	writeJSON(w, http.StatusAccepted, response)
}

func (h *HTTPHandler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "login", 10, 15*time.Minute) {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	session, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": ErrInvalidCredentials.Error()})
		return
	}
	if errors.Is(err, ErrEmailNotVerified) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "verify your email before signing in"})
		return
	}
	if err != nil {
		h.serverError(w, "login failed", err)
		return
	}
	h.setSessionCookies(w, session)
	writeJSON(w, http.StatusOK, map[string]any{"account": session.Identity})
}

func (h *HTTPHandler) Logout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if cookie, err := r.Cookie(AccessCookieName()); err == nil {
		token = cookie.Value
	}
	if err := h.auth.Logout(r.Context(), token); err != nil {
		h.serverError(w, "logout failed", err)
		return
	}
	h.clearSessionCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "signed out"})
}

func (h *HTTPHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "refresh", 30, time.Hour) {
		return
	}
	cookie, err := r.Cookie(RefreshCookieName())
	if err != nil {
		h.clearSessionCookies(w)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "refresh session is invalid or expired"})
		return
	}
	session, err := h.auth.Rotate(r.Context(), cookie.Value)
	if err != nil {
		h.clearSessionCookies(w)
		if errors.Is(err, ErrInvalidSession) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "refresh session is invalid or expired"})
			return
		}
		h.serverError(w, "session refresh failed", err)
		return
	}
	h.setSessionCookies(w, session)
	writeJSON(w, http.StatusOK, map[string]string{"message": "session refreshed"})
}

func (h *HTTPHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "forgot-password", 5, time.Hour) {
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	token, err := h.auth.ForgotPassword(r.Context(), req.Email)
	if err != nil {
		h.serverError(w, "password reset request failed", err)
		return
	}
	response := map[string]any{"message": "if the account exists, password reset instructions have been sent"}
	if token != "" {
		response["development_reset_token"] = token
		response["development_only"] = true
	}
	writeJSON(w, http.StatusAccepted, response)
}

func (h *HTTPHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if !h.allow(w, r, "reset-password", 10, time.Hour) {
		return
	}
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.auth.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		if errors.Is(err, ErrInvalidCode) || errors.Is(err, ErrInvalidInput) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.serverError(w, "password reset failed", err)
		return
	}
	h.clearSessionCookies(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated; sign in again"})
}

func (h *HTTPHandler) Account(w http.ResponseWriter, r *http.Request) {
	identity, ok := tenant.FromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	account, err := h.auth.Account(r.Context(), identity)
	if err != nil {
		if errors.Is(err, ErrInvalidSession) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "account is no longer available"})
			return
		}
		h.serverError(w, "account lookup failed", err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (h *HTTPHandler) allow(w http.ResponseWriter, r *http.Request, action string, max int, window time.Duration) bool {
	allowed, retryAfter, err := h.auth.ReserveRateLimit(r.Context(), action+":"+clientIP(r), max, window)
	if err != nil {
		h.serverError(w, "authentication rate limit failed", err)
		return false
	}
	h.cleanupMu.Lock()
	cleanupDue := time.Since(h.lastCleanup) >= time.Hour
	if cleanupDue {
		h.lastCleanup = time.Now()
	}
	h.cleanupMu.Unlock()
	if cleanupDue {
		if err := h.auth.CleanupRateLimits(r.Context()); err != nil {
			h.serverError(w, "authentication rate limit cleanup failed", err)
			return false
		}
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests"})
		return false
	}
	return true
}

func (h *HTTPHandler) setSessionCookies(w http.ResponseWriter, session *Session) {
	secure := h.environment != "development"
	http.SetCookie(w, &http.Cookie{
		Name: AccessCookieName(), Value: session.AccessToken, Path: "/", HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode, Expires: session.AccessUntil,
		MaxAge: int(time.Until(session.AccessUntil).Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name: RefreshCookieName(), Value: session.RefreshToken, Path: "/api/v1/auth/", HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode, Expires: session.RefreshUntil,
		MaxAge: int(time.Until(session.RefreshUntil).Seconds()),
	})
}

func (h *HTTPHandler) clearSessionCookies(w http.ResponseWriter) {
	for _, cookie := range []*http.Cookie{
		{Name: AccessCookieName(), Path: "/", HttpOnly: true, Secure: h.environment != "development", SameSite: http.SameSiteLaxMode, MaxAge: -1},
		{Name: RefreshCookieName(), Path: "/api/v1/auth/", HttpOnly: true, Secure: h.environment != "development", SameSite: http.SameSiteLaxMode, MaxAge: -1},
	} {
		http.SetCookie(w, cookie)
	}
}

func (h *HTTPHandler) serverError(w http.ResponseWriter, message string, err error) {
	if h.logger != nil {
		h.logger.Error(message, "error", err)
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain one JSON object"})
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func WithIdentity(ctx context.Context, identity tenant.Identity) context.Context {
	return tenant.WithIdentity(ctx, identity)
}
