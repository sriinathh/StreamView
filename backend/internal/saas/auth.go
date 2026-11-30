package saas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sriinathh/streamview/internal/tenant"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailNotVerified   = errors.New("email address is not verified")
	ErrInvalidCode        = errors.New("verification code is invalid or expired")
	ErrInvalidSession     = errors.New("session is invalid or expired")
	ErrInvalidInput       = errors.New("invalid request")
	ErrAccountExists      = errors.New("an account with this email already exists")
)

const (
	accessCookieName  = "sv_access"
	refreshCookieName = "sv_refresh"
	accessDuration    = 15 * time.Minute
	refreshDuration   = 30 * 24 * time.Hour
)

type AuthConfig struct {
	Environment string
	PublicURL   string
}

type AuthService struct {
	db     *sql.DB
	mailer EmailSender
	config AuthConfig
}

type Session struct {
	AccessToken  string
	RefreshToken string
	Identity     tenant.Identity
	AccessUntil  time.Time
	RefreshUntil time.Time
}

type Account struct {
	ID            string                 `json:"id"`
	Email         string                 `json:"email"`
	FullName      string                 `json:"full_name"`
	EmailVerified bool                   `json:"email_verified"`
	WorkspaceID   string                 `json:"workspace_id"`
	WorkspaceName string                 `json:"workspace_name"`
	CompanyName   string                 `json:"company_name"`
	Role          string                 `json:"role"`
	IsSuperAdmin  bool                   `json:"is_super_admin"`
	Subscription  *WorkspaceSubscription `json:"subscription,omitempty"`
	CreatedAt     time.Time              `json:"created_at"`
}

func NewAuthService(db *sql.DB, mailer EmailSender, cfg AuthConfig) *AuthService {
	return &AuthService{db: db, mailer: mailer, config: cfg}
}

func (s *AuthService) Register(ctx context.Context, email, password, workspaceName string) (string, error) {
	return s.RegisterWithDetails(ctx, "", email, password, workspaceName)
}

func (s *AuthService) RegisterWithDetails(ctx context.Context, fullName, email, password, workspaceName string) (string, error) {
	fullName = strings.TrimSpace(fullName)
	email = strings.ToLower(strings.TrimSpace(email))
	workspaceName = strings.TrimSpace(workspaceName)
	address, addressErr := mail.ParseAddress(email)
	if addressErr != nil || address.Address != email || len(email) > 254 || len(password) < 12 || len(password) > 72 || workspaceName == "" || len(workspaceName) > 120 {
		return "", ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	userID, err := newUUID()
	if err != nil {
		return "", err
	}
	workspaceID, err := newUUID()
	if err != nil {
		return "", err
	}
	code, err := randomCode()
	if err != nil {
		return "", err
	}
	codeHash := hashToken(code)

	// Check if this is the first user (if so, make them super admin)
	var userCount int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount)
	isSuperAdmin := (userCount == 0)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin registration: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO users (id, email, password_hash, full_name, is_super_admin) VALUES ($1, $2, $3, $4, $5)`, userID, email, string(hash), fullName, isSuperAdmin)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrAccountExists
		}
		return "", fmt.Errorf("create user: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO workspaces (id, name, company_name, workspace_type) VALUES ($1, $2, $2, 'customer')`, workspaceID, workspaceName)
	if err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO workspace_memberships (user_id, workspace_id, role) VALUES ($1, $2, 'owner')`, userID, workspaceID)
	if err != nil {
		return "", fmt.Errorf("create workspace membership: %w", err)
	}
	subID, _ := newUUID()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end)
		VALUES ($1, $2, 'free', 'monthly', 'active', NOW(), NOW() + INTERVAL '10 years')
		ON CONFLICT (workspace_id) DO NOTHING`, subID, workspaceID)
	if err != nil {
		return "", fmt.Errorf("create default workspace subscription: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO auth_codes (user_id, purpose, code_hash, expires_at)
		VALUES ($1, 'verify_email', $2, NOW() + INTERVAL '10 minutes')`, userID, codeHash)
	if err != nil {
		return "", fmt.Errorf("create email verification code: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit registration: %w", err)
	}
	if s.mailer != nil {
		_ = s.mailer.Send(ctx, BuildWelcomeEmail(email, fullName, code))
	}
	if s.config.Environment == "development" && s.mailer == nil {
		return code, nil
	}
	return "", nil
}

func (s *AuthService) VerifyEmail(ctx context.Context, email, code string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin email verification: %w", err)
	}
	defer tx.Rollback()
	var userID string
	err = tx.QueryRowContext(ctx, `
		SELECT u.id FROM users u
		JOIN auth_codes c ON c.user_id = u.id
		WHERE u.email = $1 AND c.purpose = 'verify_email' AND c.code_hash = $2
		  AND c.consumed_at IS NULL AND c.expires_at > NOW() AND c.attempts < 5
		FOR UPDATE OF u, c`, email, hashToken(code)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		if _, updateErr := tx.ExecContext(ctx, `
				UPDATE auth_codes c SET attempts = attempts + 1
				FROM users u
				WHERE c.user_id = u.id AND u.email = $1 AND c.purpose = 'verify_email'
				  AND c.consumed_at IS NULL AND c.expires_at > NOW() AND c.attempts < 5`, email); updateErr != nil {
			return fmt.Errorf("count failed email verification attempt: %w", updateErr)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("record failed email verification attempt: %w", err)
		}
		return ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("load email verification code: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_codes SET consumed_at = NOW() WHERE user_id = $1 AND purpose = 'verify_email' AND consumed_at IS NULL`, userID); err != nil {
		return fmt.Errorf("consume email verification code: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET email_verified = TRUE, updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("verify user email: %w", err)
	}
	return tx.Commit()
}

func (s *AuthService) ResendVerification(ctx context.Context, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var userID string
	var verified bool
	err := s.db.QueryRowContext(ctx, `SELECT id, email_verified FROM users WHERE email = $1`, email).Scan(&userID, &verified)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && verified) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load account for email verification: %w", err)
	}
	code, err := randomCode()
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin resend verification: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE auth_codes SET consumed_at = NOW() WHERE user_id = $1 AND purpose = 'verify_email' AND consumed_at IS NULL`, userID); err != nil {
		return "", fmt.Errorf("invalidate prior verification codes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO auth_codes (user_id, purpose, code_hash, expires_at)
		VALUES ($1, 'verify_email', $2, NOW() + INTERVAL '10 minutes')`, userID, hashToken(code)); err != nil {
		return "", fmt.Errorf("create replacement verification code: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit replacement verification code: %w", err)
	}
	if s.mailer != nil {
		if err := s.mailer.Send(ctx, Email{
			To: email, Subject: "Your StreamView verification code",
			Text: fmt.Sprintf("Your StreamView verification code is %s. It expires in 10 minutes.", code),
		}); err != nil {
			return "", err
		}
	}
	if s.config.Environment == "development" && s.mailer == nil {
		return code, nil
	}
	return "", nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var identity tenant.Identity
	var passwordHash string
	var verified bool
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.password_hash, u.email_verified, m.workspace_id, m.role
		FROM users u JOIN workspace_memberships m ON m.user_id = u.id
		JOIN workspaces w ON w.id = m.workspace_id AND w.workspace_type = 'customer'
		WHERE u.email = $1 ORDER BY m.created_at LIMIT 1`, email,
	).Scan(&identity.UserID, &passwordHash, &verified, &identity.WorkspaceID, &identity.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("load account: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}
	if !verified {
		return nil, ErrEmailNotVerified
	}
	return s.createSession(ctx, identity)
}

func (s *AuthService) createSession(ctx context.Context, identity tenant.Identity) (*Session, error) {
	accessToken, err := randomToken()
	if err != nil {
		return nil, err
	}
	refreshToken, err := randomToken()
	if err != nil {
		return nil, err
	}
	sessionID, err := newUUID()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	session := &Session{
		AccessToken: accessToken, RefreshToken: refreshToken, Identity: identity,
		AccessUntil: now.Add(accessDuration), RefreshUntil: now.Add(refreshDuration),
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO auth_sessions (id, user_id, workspace_id, access_token_hash, refresh_token_hash, access_expires_at, refresh_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		sessionID, identity.UserID, identity.WorkspaceID, hashToken(accessToken), hashToken(refreshToken), session.AccessUntil, session.RefreshUntil)
	if err != nil {
		return nil, fmt.Errorf("create auth session: %w", err)
	}
	return session, nil
}

func (s *AuthService) Authenticate(ctx context.Context, token string) (tenant.Identity, error) {
	var identity tenant.Identity
	if token == "" {
		return identity, ErrInvalidSession
	}
	err := s.db.QueryRowContext(ctx, `
		SELECT s.user_id, s.workspace_id, m.role
		FROM auth_sessions s JOIN workspace_memberships m
		  ON m.user_id = s.user_id AND m.workspace_id = s.workspace_id
		WHERE s.access_token_hash = $1 AND s.revoked_at IS NULL
		  AND s.access_expires_at > NOW()`, hashToken(token),
	).Scan(&identity.UserID, &identity.WorkspaceID, &identity.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return identity, ErrInvalidSession
	}
	if err != nil {
		return identity, fmt.Errorf("authenticate session: %w", err)
	}
	return identity, nil
}

func (s *AuthService) Rotate(ctx context.Context, refreshToken string) (*Session, error) {
	if refreshToken == "" {
		return nil, ErrInvalidSession
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin refresh rotation: %w", err)
	}
	defer tx.Rollback()
	var id string
	var identity tenant.Identity
	err = tx.QueryRowContext(ctx, `
		SELECT s.id, s.user_id, s.workspace_id, m.role
		FROM auth_sessions s JOIN workspace_memberships m
		  ON m.user_id = s.user_id AND m.workspace_id = s.workspace_id
		WHERE s.refresh_token_hash = $1 AND s.revoked_at IS NULL
		  AND s.refresh_expires_at > NOW() FOR UPDATE OF s`, hashToken(refreshToken),
	).Scan(&id, &identity.UserID, &identity.WorkspaceID, &identity.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidSession
	}
	if err != nil {
		return nil, fmt.Errorf("load refresh session: %w", err)
	}
	accessToken, err := randomToken()
	if err != nil {
		return nil, err
	}
	nextRefresh, err := randomToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	session := &Session{
		AccessToken: accessToken, RefreshToken: nextRefresh, Identity: identity,
		AccessUntil: now.Add(accessDuration), RefreshUntil: now.Add(refreshDuration),
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE auth_sessions SET access_token_hash = $1, refresh_token_hash = $2,
		  access_expires_at = $3, refresh_expires_at = $4, last_used_at = NOW()
		WHERE id = $5 AND refresh_token_hash = $6 AND revoked_at IS NULL`,
		hashToken(accessToken), hashToken(nextRefresh), session.AccessUntil, session.RefreshUntil, id, hashToken(refreshToken))
	if err != nil {
		return nil, fmt.Errorf("rotate refresh token: %w", err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		if err != nil {
			return nil, fmt.Errorf("verify refresh rotation: %w", err)
		}
		return nil, ErrInvalidSession
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit refresh rotation: %w", err)
	}
	return session, nil
}

func (s *AuthService) Logout(ctx context.Context, accessToken string) error {
	if accessToken == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE auth_sessions SET revoked_at = NOW() WHERE access_token_hash = $1 AND revoked_at IS NULL`, hashToken(accessToken))
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *AuthService) ReserveRateLimit(ctx context.Context, key string, max int, window time.Duration) (bool, int, error) {
	windowSeconds := window.Seconds()
	var count int
	var retryAfter float64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO auth_rate_limits (bucket_key, window_start, request_count, updated_at)
		VALUES ($1, NOW(), 1, NOW())
		ON CONFLICT (bucket_key) DO UPDATE SET
			window_start = CASE
				WHEN auth_rate_limits.window_start + make_interval(secs => $2) <= NOW() THEN NOW()
				ELSE auth_rate_limits.window_start
			END,
			request_count = CASE
				WHEN auth_rate_limits.window_start + make_interval(secs => $2) <= NOW() THEN 1
				ELSE auth_rate_limits.request_count + 1
			END,
			updated_at = NOW()
		RETURNING request_count,
			GREATEST(1, CEIL(EXTRACT(EPOCH FROM (window_start + make_interval(secs => $2) - NOW()))))`,
		hashToken(key), windowSeconds,
	).Scan(&count, &retryAfter)
	if err != nil {
		return false, 0, fmt.Errorf("reserve auth rate limit: %w", err)
	}
	return count <= max, int(retryAfter), nil
}

func (s *AuthService) CleanupRateLimits(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM auth_rate_limits WHERE updated_at < NOW() - INTERVAL '1 day'`); err != nil {
		return fmt.Errorf("clean auth rate limits: %w", err)
	}
	return nil
}

func (s *AuthService) ForgotPassword(ctx context.Context, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var userID string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find password reset account: %w", err)
	}
	code, err := randomToken()
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin password reset request: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE auth_codes SET consumed_at = NOW() WHERE user_id = $1 AND purpose = 'reset_password' AND consumed_at IS NULL`, userID); err != nil {
		return "", fmt.Errorf("invalidate prior password reset tokens: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO auth_codes (user_id, purpose, code_hash, expires_at)
		VALUES ($1, 'reset_password', $2, NOW() + INTERVAL '30 minutes')`,
		userID, hashToken(code))
	if err != nil {
		return "", fmt.Errorf("create password reset token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit password reset token: %w", err)
	}
	if s.mailer != nil {
		resetURL := strings.TrimRight(s.config.PublicURL, "/") + "/reset-password?token=" + code
		if err := s.mailer.Send(ctx, Email{
			To: email, Subject: "Reset your StreamView password",
			Text: "Use this link to reset your StreamView password: " + resetURL,
		}); err != nil {
			return "", err
		}
	}
	if s.config.Environment == "development" && s.mailer == nil {
		return code, nil
	}
	return "", nil
}

func (s *AuthService) ResetPassword(ctx context.Context, token, password string) error {
	if len(password) < 12 || len(password) > 72 || token == "" {
		return ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password reset: %w", err)
	}
	defer tx.Rollback()
	var userID string
	err = tx.QueryRowContext(ctx, `
		SELECT user_id FROM auth_codes
		WHERE purpose = 'reset_password' AND code_hash = $1 AND consumed_at IS NULL AND expires_at > NOW()
		FOR UPDATE`, hashToken(token)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("validate password reset token: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, string(hash), userID); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_codes SET consumed_at = NOW() WHERE user_id = $1 AND purpose = 'reset_password' AND consumed_at IS NULL`, userID); err != nil {
		return fmt.Errorf("consume password reset tokens: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return fmt.Errorf("revoke sessions after password reset: %w", err)
	}
	return tx.Commit()
}

func (s *AuthService) Account(ctx context.Context, identity tenant.Identity) (*Account, error) {
	account := new(Account)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, COALESCE(u.full_name, ''), u.email_verified,
		       w.id, w.name, COALESCE(w.company_name, ''), m.role,
		       COALESCE(u.is_super_admin, FALSE), u.created_at
		FROM users u JOIN workspace_memberships m ON m.user_id = u.id
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE u.id = $1 AND w.id = $2 AND w.workspace_type = 'customer'`,
		identity.UserID, identity.WorkspaceID,
	).Scan(
		&account.ID, &account.Email, &account.FullName, &account.EmailVerified,
		&account.WorkspaceID, &account.WorkspaceName, &account.CompanyName,
		&account.Role, &account.IsSuperAdmin, &account.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidSession
	}
	if err != nil {
		return nil, fmt.Errorf("load account profile: %w", err)
	}

	// Fetch subscription
	sub := new(WorkspaceSubscription)
	var subID sql.NullString
	subErr := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.workspace_id, s.plan_id, p.name, s.billing_cycle, s.status,
		       s.current_period_start, s.current_period_end, s.cancel_at_period_end,
		       p.max_streams, p.max_views, p.price_monthly_inr, p.price_yearly_inr
		FROM subscriptions s
		JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.workspace_id = $1`, identity.WorkspaceID,
	).Scan(
		&subID, &sub.WorkspaceID, &sub.PlanID, &sub.PlanName, &sub.BillingCycle, &sub.Status,
		&sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CancelAtPeriodEnd,
		&sub.MaxStreams, &sub.MaxViews, &sub.PriceMonthlyINR, &sub.PriceYearlyINR,
	)
	if subErr == nil {
		sub.ID = subID.String
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM streams WHERE workspace_id = $1`, identity.WorkspaceID).Scan(&sub.ActiveStreams)
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM views WHERE workspace_id = $1`, identity.WorkspaceID).Scan(&sub.ActiveViews)
		account.Subscription = sub
	}

	return account, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func randomCode() (string, error) {
	value := make([]byte, 4)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate verification code: %w", err)
	}
	number := (uint32(value[0])<<24 | uint32(value[1])<<16 | uint32(value[2])<<8 | uint32(value[3])) % 1000000
	return fmt.Sprintf("%06d", number), nil
}

func newUUID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "23505") || strings.Contains(strings.ToLower(err.Error()), "unique")
}

func AccessCookieName() string  { return accessCookieName }
func RefreshCookieName() string { return refreshCookieName }
