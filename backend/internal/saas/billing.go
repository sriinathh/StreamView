package saas

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrPlanNotFound      = errors.New("subscription plan not found")
	ErrQuotaExceeded     = errors.New("plan limit exceeded: please upgrade your subscription")
	ErrInvalidSignature  = errors.New("invalid payment signature")
	ErrUnauthorizedAdmin = errors.New("unauthorized: super admin privilege required")
)

type SubscriptionPlan struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	PriceMonthlyINR int      `json:"price_monthly_inr"`
	PriceYearlyINR  int      `json:"price_yearly_inr"`
	MaxStreams      int      `json:"max_streams"`
	MaxViews        int      `json:"max_views"`
	MaxEventsPerSec int      `json:"max_events_per_sec"`
	HistoryDays     int      `json:"history_days"`
	Features        []string `json:"features"`
	IsActive        bool     `json:"is_active"`
}

type WorkspaceSubscription struct {
	ID                     string    `json:"id"`
	WorkspaceID            string    `json:"workspace_id"`
	PlanID                 string    `json:"plan_id"`
	PlanName               string    `json:"plan_name"`
	BillingCycle           string    `json:"billing_cycle"`
	Status                 string    `json:"status"`
	CurrentPeriodStart     time.Time `json:"current_period_start"`
	CurrentPeriodEnd       time.Time `json:"current_period_end"`
	CancelAtPeriodEnd      bool      `json:"cancel_at_period_end"`
	RazorpaySubscriptionID string    `json:"razorpay_subscription_id,omitempty"`
	MaxStreams             int       `json:"max_streams"`
	MaxViews               int       `json:"max_views"`
	ActiveStreams          int       `json:"active_streams"`
	ActiveViews            int       `json:"active_views"`
	PriceMonthlyINR        int       `json:"price_monthly_inr"`
	PriceYearlyINR         int       `json:"price_yearly_inr"`
}

type PaymentTransaction struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	SubscriptionID    string    `json:"subscription_id"`
	RazorpayPaymentID string    `json:"razorpay_payment_id"`
	RazorpayOrderID   string    `json:"razorpay_order_id"`
	AmountINR         int       `json:"amount_inr"`
	Currency          string    `json:"currency"`
	Status            string    `json:"status"`
	ErrorCode         string    `json:"error_code,omitempty"`
	ErrorDescription  string    `json:"error_description,omitempty"`
	InvoiceURL        string    `json:"invoice_url,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type APIKeyItem struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type CreatedAPIKey struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Key       string    `json:"key"`
	KeyPrefix string    `json:"key_prefix"`
	CreatedAt time.Time `json:"created_at"`
}

type AdminStats struct {
	TotalWorkspaces     int       `json:"total_workspaces"`
	ActiveUsers         int       `json:"active_users"`
	ActiveSubscriptions int       `json:"active_subscriptions"`
	FreeAccounts        int       `json:"free_accounts"`
	MRR                 int       `json:"mrr"`
	ARR                 int       `json:"arr"`
	TotalTransactions   int       `json:"total_transactions"`
	FailedPayments      int       `json:"failed_payments"`
	SystemStatus        string    `json:"system_status"`
	GeneratedAt         time.Time `json:"generated_at"`
}

type AdminWorkspaceItem struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	CompanyName  string    `json:"company_name"`
	ContactEmail string    `json:"contact_email"`
	OwnerEmail   string    `json:"owner_email"`
	PlanID       string    `json:"plan_id"`
	PlanName     string    `json:"plan_name"`
	Status       string    `json:"status"`
	StreamsCount int       `json:"streams_count"`
	ViewsCount   int       `json:"views_count"`
	CreatedAt    time.Time `json:"created_at"`
}

type BillingService struct {
	db            *sql.DB
	mailer        EmailSender
	keyID         string
	keySecret     string
	webhookSecret string
	publicURL     string
}

func NewBillingService(db *sql.DB, mailer EmailSender, keyID, keySecret, webhookSecret, publicURL string) *BillingService {
	return &BillingService{
		db:            db,
		mailer:        mailer,
		keyID:         strings.TrimSpace(keyID),
		keySecret:     strings.TrimSpace(keySecret),
		webhookSecret: strings.TrimSpace(webhookSecret),
		publicURL:     publicURL,
	}
}

func (s *BillingService) KeyID() string {
	return s.keyID
}

// ListPlans fetches all active subscription plans.
func (s *BillingService) ListPlans(ctx context.Context) ([]SubscriptionPlan, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, price_monthly_inr, price_yearly_inr,
		       max_streams, max_views, max_events_per_sec, history_days, features, is_active
		FROM subscription_plans
		WHERE is_active = TRUE
		ORDER BY price_monthly_inr ASC`)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()

	var plans []SubscriptionPlan
	for rows.Next() {
		var p SubscriptionPlan
		var featBytes []byte
		if err := rows.Scan(
			&p.ID, &p.Name, &p.Description, &p.PriceMonthlyINR, &p.PriceYearlyINR,
			&p.MaxStreams, &p.MaxViews, &p.MaxEventsPerSec, &p.HistoryDays, &featBytes, &p.IsActive,
		); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		if len(featBytes) > 0 {
			_ = json.Unmarshal(featBytes, &p.Features)
		}
		if p.Features == nil {
			p.Features = []string{}
		}
		plans = append(plans, p)
	}
	return plans, rows.Err()
}

// GetWorkspaceSubscription retrieves the active subscription and usage for a workspace.
func (s *BillingService) GetWorkspaceSubscription(ctx context.Context, workspaceID string) (*WorkspaceSubscription, error) {
	sub := new(WorkspaceSubscription)
	var subID sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.workspace_id, s.plan_id, p.name, s.billing_cycle, s.status,
		       s.current_period_start, s.current_period_end, s.cancel_at_period_end,
		       COALESCE(s.razorpay_subscription_id, ''),
		       p.max_streams, p.max_views, p.price_monthly_inr, p.price_yearly_inr
		FROM subscriptions s
		JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.workspace_id = $1`, workspaceID,
	).Scan(
		&subID, &sub.WorkspaceID, &sub.PlanID, &sub.PlanName, &sub.BillingCycle, &sub.Status,
		&sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CancelAtPeriodEnd,
		&sub.RazorpaySubscriptionID, &sub.MaxStreams, &sub.MaxViews,
		&sub.PriceMonthlyINR, &sub.PriceYearlyINR,
	)
	if errors.Is(err, sql.ErrNoRows) {
		// Provision default free tier if missing
		defID, _ := newUUID()
		_, _ = s.db.ExecContext(ctx, `
			INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end)
			VALUES ($1, $2, 'free', 'monthly', 'active', NOW(), NOW() + INTERVAL '10 years')
			ON CONFLICT (workspace_id) DO NOTHING`, defID, workspaceID)
		return s.GetWorkspaceSubscription(ctx, workspaceID)
	}
	if err != nil {
		return nil, fmt.Errorf("load workspace subscription: %w", err)
	}
	sub.ID = subID.String

	// Count active streams and views for this workspace
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM streams WHERE workspace_id = $1`, workspaceID).Scan(&sub.ActiveStreams)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM views WHERE workspace_id = $1`, workspaceID).Scan(&sub.ActiveViews)

	return sub, nil
}

// CreateSubscriptionOrder prepares an order for Razorpay Checkout or activates Free plan directly.
func (s *BillingService) CreateSubscriptionOrder(ctx context.Context, workspaceID, userID, planID, cycle string) (map[string]any, error) {
	cycle = strings.ToLower(strings.TrimSpace(cycle))
	if cycle != "yearly" {
		cycle = "monthly"
	}
	var plan SubscriptionPlan
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, price_monthly_inr, price_yearly_inr
		FROM subscription_plans WHERE id = $1 AND is_active = TRUE`, planID,
	).Scan(&plan.ID, &plan.Name, &plan.PriceMonthlyINR, &plan.PriceYearlyINR)
	if err != nil {
		return nil, ErrPlanNotFound
	}

	// 1. If free tier, update subscription directly
	if plan.PriceMonthlyINR == 0 {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end, updated_at)
			VALUES ($1, $2, 'free', 'monthly', 'active', NOW(), NOW() + INTERVAL '10 years', NOW())
			ON CONFLICT (workspace_id) DO UPDATE SET
				plan_id = 'free',
				billing_cycle = 'monthly',
				status = 'active',
				cancel_at_period_end = FALSE,
				current_period_end = NOW() + INTERVAL '10 years',
				updated_at = NOW()`,
			mustUUID(), workspaceID,
		)
		if err != nil {
			return nil, fmt.Errorf("activate free plan: %w", err)
		}
		return map[string]any{
			"status":  "active",
			"plan_id": "free",
			"message": "Free Developer plan activated successfully",
		}, nil
	}

	amountINR := plan.PriceMonthlyINR
	if cycle == "yearly" {
		amountINR = plan.PriceYearlyINR
	}

	// 2. Generate Razorpay checkout payload
	orderID := fmt.Sprintf("order_sv_%s_%d", randomHex(8), time.Now().Unix())
	return map[string]any{
		"status":      "created",
		"order_id":    orderID,
		"plan_id":     plan.ID,
		"plan_name":   plan.Name,
		"cycle":       cycle,
		"amount_inr":  amountINR,
		"amount_paise": amountINR * 100,
		"currency":    "INR",
		"key_id":      s.keyID,
	}, nil
}

// VerifyPayment checks signature, activates paid subscription, logs transaction, and emails receipt.
func (s *BillingService) VerifyPayment(ctx context.Context, workspaceID, paymentID, orderID, signature, planID, cycle string) (*WorkspaceSubscription, error) {
	if paymentID == "" || orderID == "" {
		return nil, errors.New("payment_id and order_id are required")
	}

	// Signature verification:
	// If Razorpay KeySecret is configured, verify HMAC SHA-256
	if s.keySecret != "" && signature != "" {
		data := orderID + "|" + paymentID
		h := hmac.New(sha256.New, []byte(s.keySecret))
		h.Write([]byte(data))
		expectedSignature := hex.EncodeToString(h.Sum(nil))
		if !hmac.Equal([]byte(expectedSignature), []byte(signature)) {
			return nil, ErrInvalidSignature
		}
	}

	cycle = strings.ToLower(strings.TrimSpace(cycle))
	if cycle != "yearly" {
		cycle = "monthly"
	}
	periodDuration := 30 * 24 * time.Hour
	if cycle == "yearly" {
		periodDuration = 365 * 24 * time.Hour
	}

	var plan SubscriptionPlan
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, price_monthly_inr, price_yearly_inr
		FROM subscription_plans WHERE id = $1`, planID,
	).Scan(&plan.ID, &plan.Name, &plan.PriceMonthlyINR, &plan.PriceYearlyINR)
	if err != nil {
		return nil, ErrPlanNotFound
	}
	amountINR := plan.PriceMonthlyINR
	if cycle == "yearly" {
		amountINR = plan.PriceYearlyINR
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin verify payment tx: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	periodEnd := now.Add(periodDuration)
	subUUID := mustUUID()

	// Update or insert subscription
	_, err = tx.ExecContext(ctx, `
		INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end, razorpay_subscription_id, cancel_at_period_end, updated_at)
		VALUES ($1, $2, $3, $4, 'active', $5, $6, $7, FALSE, $8)
		ON CONFLICT (workspace_id) DO UPDATE SET
			plan_id = EXCLUDED.plan_id,
			billing_cycle = EXCLUDED.billing_cycle,
			status = 'active',
			current_period_start = EXCLUDED.current_period_start,
			current_period_end = EXCLUDED.current_period_end,
			razorpay_subscription_id = EXCLUDED.razorpay_subscription_id,
			cancel_at_period_end = FALSE,
			updated_at = NOW()`,
		subUUID, workspaceID, plan.ID, cycle, now, periodEnd, orderID, now,
	)
	if err != nil {
		return nil, fmt.Errorf("update subscription: %w", err)
	}

	// Record payment transaction
	transID := mustUUID()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO payment_transactions (id, workspace_id, razorpay_payment_id, razorpay_order_id, razorpay_signature, amount_inr, currency, status, invoice_url, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'INR', 'success', $7, $8)`,
		transID, workspaceID, paymentID, orderID, signature, amountINR, fmt.Sprintf("https://app.streamview.cloud/invoices/%s", paymentID), now,
	)
	if err != nil {
		return nil, fmt.Errorf("record transaction: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit verify payment: %w", err)
	}

	// Send confirmation email asynchronously
	go func() {
		var ownerEmail, companyName string
		_ = s.db.QueryRowContext(context.Background(), `
			SELECT u.email, COALESCE(w.company_name, w.name)
			FROM users u
			JOIN workspace_memberships m ON m.user_id = u.id
			JOIN workspaces w ON w.id = m.workspace_id
			WHERE m.workspace_id = $1 AND m.role = 'owner'
			LIMIT 1`, workspaceID,
		).Scan(&ownerEmail, &companyName)

		if ownerEmail != "" && s.mailer != nil {
			emailCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = s.mailer.Send(emailCtx, BuildSubscriptionActivatedEmail(ownerEmail, companyName, plan.Name, cycle, amountINR))
			_ = s.mailer.Send(emailCtx, BuildPaymentSuccessEmail(ownerEmail, companyName, paymentID, plan.Name, amountINR))
		}
	}()

	return s.GetWorkspaceSubscription(ctx, workspaceID)
}

// CancelSubscription marks a subscription to cancel at period end.
func (s *BillingService) CancelSubscription(ctx context.Context, workspaceID string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscriptions
		SET cancel_at_period_end = TRUE, updated_at = NOW()
		WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return fmt.Errorf("cancel subscription: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return errors.New("no active subscription found to cancel")
	}

	go func() {
		var ownerEmail, companyName, planName string
		var periodEnd time.Time
		_ = s.db.QueryRowContext(context.Background(), `
			SELECT u.email, COALESCE(w.company_name, w.name), p.name, s.current_period_end
			FROM users u
			JOIN workspace_memberships m ON m.user_id = u.id
			JOIN workspaces w ON w.id = m.workspace_id
			JOIN subscriptions s ON s.workspace_id = w.id
			JOIN subscription_plans p ON p.id = s.plan_id
			WHERE m.workspace_id = $1 AND m.role = 'owner'
			LIMIT 1`, workspaceID,
		).Scan(&ownerEmail, &companyName, &planName, &periodEnd)

		if ownerEmail != "" && s.mailer != nil {
			emailCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = s.mailer.Send(emailCtx, BuildSubscriptionCanceledEmail(ownerEmail, companyName, planName, periodEnd.Format("Jan 02, 2006")))
		}
	}()

	return nil
}

// ListTransactions retrieves payment history for a workspace.
func (s *BillingService) ListTransactions(ctx context.Context, workspaceID string) ([]PaymentTransaction, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, COALESCE(subscription_id::text, ''), razorpay_payment_id,
		       razorpay_order_id, amount_inr, currency, status, error_code, error_description,
		       invoice_url, created_at
		FROM payment_transactions
		WHERE workspace_id = $1
		ORDER BY created_at DESC
		LIMIT 100`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	var list []PaymentTransaction
	for rows.Next() {
		var t PaymentTransaction
		if err := rows.Scan(
			&t.ID, &t.WorkspaceID, &t.SubscriptionID, &t.RazorpayPaymentID,
			&t.RazorpayOrderID, &t.AmountINR, &t.Currency, &t.Status,
			&t.ErrorCode, &t.ErrorDescription, &t.InvoiceURL, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// CheckQuota validates if workspace is allowed to create another stream or view.
func (s *BillingService) CheckQuota(ctx context.Context, workspaceID, resource string) error {
	var maxAllowed int
	err := s.db.QueryRowContext(ctx, `
		SELECT CASE WHEN $2 = 'stream' THEN p.max_streams ELSE p.max_views END
		FROM subscriptions s
		JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.workspace_id = $1 AND s.status = 'active'`,
		workspaceID, resource,
	).Scan(&maxAllowed)
	if errors.Is(err, sql.ErrNoRows) {
		// Fallback to Free Developer limits
		if resource == "stream" {
			maxAllowed = 2
		} else {
			maxAllowed = 3
		}
	} else if err != nil {
		return fmt.Errorf("check plan quota: %w", err)
	}

	// -1 means unlimited
	if maxAllowed < 0 {
		return nil
	}

	var currentCount int
	if resource == "stream" {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM streams WHERE workspace_id = $1`, workspaceID).Scan(&currentCount)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM views WHERE workspace_id = $1`, workspaceID).Scan(&currentCount)
	}
	if err != nil {
		return fmt.Errorf("count existing %s resources: %w", resource, err)
	}

	if currentCount >= maxAllowed {
		return fmt.Errorf("%w: you have reached the maximum allowed %ss (%d) for your plan", ErrQuotaExceeded, resource, maxAllowed)
	}
	return nil
}

// API Key Management
func (s *BillingService) ListAPIKeys(ctx context.Context, workspaceID string) ([]APIKeyItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, key_prefix, last_used_at, created_at
		FROM api_keys
		WHERE workspace_id = $1 AND revoked_at IS NULL
		ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()

	var keys []APIKeyItem
	for rows.Next() {
		var k APIKeyItem
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

func (s *BillingService) CreateAPIKey(ctx context.Context, workspaceID, userID, name string) (*CreatedAPIKey, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Default API Key"
	}
	rawSecret, err := randomToken()
	if err != nil {
		return nil, err
	}
	plainKey := fmt.Sprintf("sv_live_%s", rawSecret)
	prefix := plainKey[:12] + "..."
	hash := hashToken(plainKey)
	keyID := mustUUID()

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO api_keys (id, workspace_id, name, key_prefix, key_hash, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
		keyID, workspaceID, name, prefix, hash, userID)
	if err != nil {
		return nil, fmt.Errorf("insert api key: %w", err)
	}

	return &CreatedAPIKey{
		ID:        keyID,
		Name:      name,
		Key:       plainKey,
		KeyPrefix: prefix,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (s *BillingService) RevokeAPIKey(ctx context.Context, workspaceID, keyID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE api_keys SET revoked_at = NOW()
		WHERE id = $1 AND workspace_id = $2`, keyID, workspaceID)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	return nil
}

// Profile management
func (s *BillingService) UpdateProfile(ctx context.Context, userID, workspaceID, fullName, companyName, website string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if fullName != "" {
		_, err = tx.ExecContext(ctx, `UPDATE users SET full_name = $1, updated_at = NOW() WHERE id = $2`, strings.TrimSpace(fullName), userID)
		if err != nil {
			return fmt.Errorf("update user name: %w", err)
		}
	}
	if companyName != "" || website != "" {
		_, err = tx.ExecContext(ctx, `
			UPDATE workspaces
			SET company_name = CASE WHEN $1 != '' THEN $1 ELSE company_name END,
			    website = CASE WHEN $2 != '' THEN $2 ELSE website END,
			    updated_at = NOW()
			WHERE id = $3`,
			strings.TrimSpace(companyName), strings.TrimSpace(website), workspaceID)
		if err != nil {
			return fmt.Errorf("update workspace company: %w", err)
		}
	}
	return tx.Commit()
}

// Super Admin platform management
func (s *BillingService) GetAdminStats(ctx context.Context) (*AdminStats, error) {
	stats := &AdminStats{
		SystemStatus: "healthy",
		GeneratedAt:  time.Now().UTC(),
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspaces WHERE workspace_type = 'customer'`).Scan(&stats.TotalWorkspaces)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&stats.ActiveUsers)
	_ = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM subscriptions
		WHERE plan_id != 'free' AND status = 'active' AND current_period_end > NOW()`,
	).Scan(&stats.ActiveSubscriptions)
	_ = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM subscriptions
		WHERE plan_id = 'free' OR status != 'active' OR current_period_end <= NOW()`,
	).Scan(&stats.FreeAccounts)
	_ = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(p.price_monthly_inr), 0)
		FROM subscriptions s
		JOIN subscription_plans p ON p.id = s.plan_id
		WHERE s.status = 'active' AND s.current_period_end > NOW()`,
	).Scan(&stats.MRR)
	stats.ARR = stats.MRR * 12
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM payment_transactions WHERE status = 'success'`).Scan(&stats.TotalTransactions)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM payment_transactions WHERE status = 'failed'`).Scan(&stats.FailedPayments)

	return stats, nil
}

func (s *BillingService) ListAdminWorkspaces(ctx context.Context) ([]AdminWorkspaceItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.id, w.name, COALESCE(w.company_name, ''), COALESCE(w.contact_email, ''),
		       COALESCE(u.email, ''), COALESCE(s.plan_id, 'free'), COALESCE(p.name, 'Free Developer'),
		       COALESCE(s.status, 'active'),
		       (SELECT COUNT(*) FROM streams st WHERE st.workspace_id = w.id),
		       (SELECT COUNT(*) FROM views vi WHERE vi.workspace_id = w.id),
		       w.created_at
		FROM workspaces w
		LEFT JOIN workspace_memberships m ON m.workspace_id = w.id AND m.role = 'owner'
		LEFT JOIN users u ON u.id = m.user_id
		LEFT JOIN subscriptions s ON s.workspace_id = w.id
		LEFT JOIN subscription_plans p ON p.id = s.plan_id
		WHERE w.workspace_type = 'customer'
		ORDER BY w.created_at DESC
		LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("admin list workspaces: %w", err)
	}
	defer rows.Close()

	var list []AdminWorkspaceItem
	for rows.Next() {
		var item AdminWorkspaceItem
		if err := rows.Scan(
			&item.ID, &item.Name, &item.CompanyName, &item.ContactEmail,
			&item.OwnerEmail, &item.PlanID, &item.PlanName, &item.Status,
			&item.StreamsCount, &item.ViewsCount, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin workspace item: %w", err)
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *BillingService) AdminSetWorkspacePlan(ctx context.Context, workspaceID, planID string) error {
	var planExists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subscription_plans WHERE id = $1)`, planID).Scan(&planExists)
	if err != nil || !planExists {
		return ErrPlanNotFound
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO subscriptions (id, workspace_id, plan_id, billing_cycle, status, current_period_start, current_period_end, updated_at)
		VALUES ($1, $2, $3, 'monthly', 'active', NOW(), NOW() + INTERVAL '1 year', NOW())
		ON CONFLICT (workspace_id) DO UPDATE SET
			plan_id = $3,
			status = 'active',
			current_period_end = NOW() + INTERVAL '1 year',
			updated_at = NOW()`,
		mustUUID(), workspaceID, planID,
	)
	if err != nil {
		return fmt.Errorf("admin set plan: %w", err)
	}
	return nil
}

func (s *BillingService) ListAdminTransactions(ctx context.Context) ([]PaymentTransaction, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, COALESCE(subscription_id::text, ''), razorpay_payment_id,
		       razorpay_order_id, amount_inr, currency, status, error_code, error_description,
		       invoice_url, created_at
		FROM payment_transactions
		ORDER BY created_at DESC
		LIMIT 150`)
	if err != nil {
		return nil, fmt.Errorf("admin list transactions: %w", err)
	}
	defer rows.Close()

	var list []PaymentTransaction
	for rows.Next() {
		var t PaymentTransaction
		if err := rows.Scan(
			&t.ID, &t.WorkspaceID, &t.SubscriptionID, &t.RazorpayPaymentID,
			&t.RazorpayOrderID, &t.AmountINR, &t.Currency, &t.Status,
			&t.ErrorCode, &t.ErrorDescription, &t.InvoiceURL, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin transaction: %w", err)
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// Webhook processing for Razorpay events
func (s *BillingService) HandleWebhook(ctx context.Context, body []byte, signature string) error {
	if s.webhookSecret != "" && signature != "" {
		h := hmac.New(sha256.New, []byte(s.webhookSecret))
		h.Write(body)
		expected := hex.EncodeToString(h.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(signature)) {
			return ErrInvalidSignature
		}
	}

	var payload struct {
		Event   string `json:"event"`
		Payload struct {
			Payment struct {
				Entity struct {
					ID          string `json:"id"`
					OrderID     string `json:"order_id"`
					Amount      int    `json:"amount"`
					Currency    string `json:"currency"`
					Status      string `json:"status"`
					ErrorCode   string `json:"error_code"`
					ErrorDesc   string `json:"error_description"`
					Notes       map[string]string `json:"notes"`
				} `json:"entity"`
			} `json:"payment"`
			Subscription struct {
				Entity struct {
					ID       string `json:"id"`
					PlanID   string `json:"plan_id"`
					Status   string `json:"status"`
					Notes    map[string]string `json:"notes"`
				} `json:"entity"`
			} `json:"subscription"`
		} `json:"payload"`
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("parse webhook json: %w", err)
	}

	switch payload.Event {
	case "payment.captured":
		p := payload.Payload.Payment.Entity
		workspaceID := p.Notes["workspace_id"]
		if workspaceID != "" {
			_, _ = s.db.ExecContext(ctx, `
				INSERT INTO payment_transactions (id, workspace_id, razorpay_payment_id, razorpay_order_id, amount_inr, currency, status, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, 'success', NOW())
				ON CONFLICT DO NOTHING`,
				mustUUID(), workspaceID, p.ID, p.OrderID, p.Amount/100, p.Currency,
			)
		}
	case "payment.failed":
		p := payload.Payload.Payment.Entity
		workspaceID := p.Notes["workspace_id"]
		if workspaceID != "" {
			_, _ = s.db.ExecContext(ctx, `
				INSERT INTO payment_transactions (id, workspace_id, razorpay_payment_id, razorpay_order_id, amount_inr, currency, status, error_code, error_description, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, 'failed', $7, $8, NOW())`,
				mustUUID(), workspaceID, p.ID, p.OrderID, p.Amount/100, p.Currency, p.ErrorCode, p.ErrorDesc,
			)
		}
	}

	return nil
}

func mustUUID() string {
	id, err := newUUID()
	if err != nil {
		return "00000000-0000-4000-8000-000000000001"
	}
	return id
}

func randomHex(length int) string {
	b := make([]byte, length)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
