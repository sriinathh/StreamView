package saas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Email struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type EmailSender interface {
	Send(context.Context, Email) error
}

type ResendSender struct {
	apiKey string
	from   string
	client *http.Client
}

func NewResendSender(apiKey, from string) *ResendSender {
	return &ResendSender{
		apiKey: strings.TrimSpace(apiKey),
		from:   strings.TrimSpace(from),
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *ResendSender) Send(ctx context.Context, email Email) error {
	if s.apiKey == "" || s.from == "" {
		return fmt.Errorf("Resend email provider is not configured")
	}
	payloadData := map[string]any{
		"from":    s.from,
		"to":      []string{email.To},
		"subject": email.Subject,
		"text":    email.Text,
	}
	if email.HTML != "" {
		payloadData["html"] = email.HTML
	}
	payload, err := json.Marshal(payloadData)
	if err != nil {
		return fmt.Errorf("encode email request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create email request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send email through Resend: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Resend returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// LogEmailSender logs outgoing transactional emails for development or preview mode.
type LogEmailSender struct {
	logger *slog.Logger
}

func NewLogEmailSender(logger *slog.Logger) *LogEmailSender {
	return &LogEmailSender{logger: logger}
}

func (s *LogEmailSender) Send(ctx context.Context, email Email) error {
	if s.logger != nil {
		s.logger.Info("transactional email dispatched", "to", email.To, "subject", email.Subject)
	}
	return nil
}

// Branded HTML email layout helper
func wrapEmailTemplate(heading, intro, bodyContent, ctaLabel, ctaURL string) string {
	ctaButton := ""
	if ctaLabel != "" && ctaURL != "" {
		ctaButton = fmt.Sprintf(`
		<div style="margin: 28px 0; text-align: center;">
			<a href="%s" style="background: linear-gradient(135deg, #713CEB 0%%, #5122CD 100%%); color: #ffffff; text-decoration: none; padding: 13px 28px; border-radius: 8px; font-weight: 700; font-size: 14px; display: inline-block; box-shadow: 0 4px 14px rgba(113, 60, 235, 0.35);">%s</a>
		</div>`, ctaURL, ctaLabel)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
	<meta charset="utf-8">
	<meta name="viewport" content="width=device-width, initial-scale=1.0">
	<title>%s</title>
</head>
<body style="margin: 0; padding: 0; background-color: #F0EFFB; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; color: #17162F; line-height: 1.6;">
	<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #F0EFFB; padding: 40px 15px;">
		<tr>
			<td align="center">
				<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="max-width: 580px; background-color: #ffffff; border-radius: 12px; border: 1px solid #E4E1F1; overflow: hidden; box-shadow: 0 10px 25px rgba(25, 20, 50, 0.05);">
					<!-- Header -->
					<tr>
						<td style="background-color: #191432; padding: 28px 36px; border-bottom: 2px solid #713CEB;">
							<div style="display: flex; align-items: center; gap: 10px;">
								<span style="display: inline-block; width: 32px; height: 32px; line-height: 32px; text-align: center; background: linear-gradient(135deg, #713CEB, #5122CD); color: #fff; border-radius: 8px; font-weight: 800; font-size: 18px;">S</span>
								<span style="font-size: 20px; font-weight: 800; color: #ffffff; letter-spacing: -0.02em; margin-left: 8px;">StreamView <span style="color: #9C83EE; font-size: 13px; font-weight: 600;">Cloud</span></span>
							</div>
						</td>
					</tr>
					<!-- Content -->
					<tr>
						<td style="padding: 36px 36px 28px;">
							<h1 style="margin: 0 0 12px 0; color: #17162F; font-size: 22px; font-weight: 750; letter-spacing: -0.02em;">%s</h1>
							<p style="margin: 0 0 20px 0; color: #77758F; font-size: 15px;">%s</p>
							%s
							%s
						</td>
					</tr>
					<!-- Footer -->
					<tr>
						<td style="background-color: #F9F8FD; padding: 22px 36px; border-top: 1px solid #ECEAF5; font-size: 12px; color: #9E9BB3; text-align: center;">
							<p style="margin: 0 0 6px 0;">This email was sent by <strong>StreamView Cloud</strong>. Real-time streaming materialized views.</p>
							<p style="margin: 0;">If you did not initiate this request, you can safely ignore this email.</p>
						</td>
					</tr>
				</table>
			</td>
		</tr>
	</table>
</body>
</html>`, heading, heading, intro, bodyContent, ctaButton)
}

// BuildWelcomeEmail constructs the welcome & verification email.
func BuildWelcomeEmail(to, fullName, code string) Email {
	greeting := "Welcome to StreamView Cloud"
	if fullName != "" {
		greeting = fmt.Sprintf("Welcome, %s!", fullName)
	}
	intro := "Thank you for creating an account on StreamView Cloud. To activate your workspace and begin processing real-time event streams, please verify your email."
	body := fmt.Sprintf(`
	<div style="background-color: #F7F6FD; border: 1px solid #E4E1F1; border-radius: 8px; padding: 20px; text-align: center; margin: 20px 0;">
		<span style="display: block; font-size: 12px; font-weight: 700; color: #77758F; text-transform: uppercase; letter-spacing: 0.08em; margin-bottom: 6px;">Your 6-Digit Verification Code</span>
		<span style="font-size: 32px; font-weight: 800; font-family: monospace; letter-spacing: 0.18em; color: #713CEB;">%s</span>
		<p style="margin: 8px 0 0 0; font-size: 12px; color: #9E9BB3;">This code expires in 10 minutes.</p>
	</div>`, code)

	return Email{
		To:      to,
		Subject: "Verify your StreamView account",
		Text:    fmt.Sprintf("Your StreamView verification code is %s. It expires in 10 minutes.", code),
		HTML:    wrapEmailTemplate(greeting, intro, body, "", ""),
	}
}

// BuildPasswordResetEmail constructs a password reset notification.
func BuildPasswordResetEmail(to, resetURL string) Email {
	heading := "Reset your StreamView password"
	intro := "We received a request to reset the password for your StreamView account. Click the button below to choose a new password."
	body := fmt.Sprintf(`
	<div style="background-color: #F7F6FD; border-left: 4px solid #713CEB; padding: 14px 16px; margin: 20px 0; font-size: 13px; color: #55516C;">
		This password reset link is valid for <strong>30 minutes</strong> and can only be used once. If you did not make this request, your account remains secure.
	</div>
	<p style="font-size: 12px; color: #77758F;">Or copy and paste this link into your browser:<br><span style="font-family: monospace; color: #713CEB; word-break: break-all;">%s</span></p>`, resetURL)

	return Email{
		To:      to,
		Subject: "Reset your StreamView password",
		Text:    "Use this link to reset your StreamView password: " + resetURL,
		HTML:    wrapEmailTemplate(heading, intro, body, "Reset Password", resetURL),
	}
}

// BuildSubscriptionActivatedEmail constructs a subscription confirmation notice.
func BuildSubscriptionActivatedEmail(to, companyName, planName, cycle string, amountINR int) Email {
	heading := fmt.Sprintf("Subscription Activated: %s", planName)
	intro := fmt.Sprintf("Great news! Your %s subscription for %s is now active on StreamView Cloud.", planName, companyName)
	body := fmt.Sprintf(`
	<div style="background-color: #F7F6FD; border: 1px solid #E4E1F1; border-radius: 8px; padding: 20px; margin: 20px 0;">
		<table width="100%%" border="0" cellspacing="0" cellpadding="6" style="font-size: 14px;">
			<tr>
				<td style="color: #77758F;">Plan:</td>
				<td align="right" style="font-weight: 700; color: #17162F;">%s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Billing Cycle:</td>
				<td align="right" style="font-weight: 700; color: #17162F; text-transform: capitalize;">%s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Amount:</td>
				<td align="right" style="font-weight: 800; color: #16A34A;">₹%d / %s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Status:</td>
				<td align="right"><span style="background-color: #DCFCE7; color: #16A34A; padding: 3px 8px; border-radius: 12px; font-weight: 700; font-size: 12px;">Active</span></td>
			</tr>
		</table>
	</div>
	<p style="font-size: 14px; color: #55516C;">You now have full access to your plan's streaming pipelines, materialized views, continuous SQL queries and increased event quotas.</p>`, planName, cycle, amountINR, cycle)

	return Email{
		To:      to,
		Subject: fmt.Sprintf("StreamView Subscription Activated - %s", planName),
		Text:    fmt.Sprintf("Your StreamView %s subscription for %s is now active (₹%d / %s).", planName, companyName, amountINR, cycle),
		HTML:    wrapEmailTemplate(heading, intro, body, "Open Dashboard", "https://app.streamview.cloud/app"),
	}
}

// BuildPaymentSuccessEmail constructs a payment receipt email.
func BuildPaymentSuccessEmail(to, companyName, paymentID, planName string, amountINR int) Email {
	heading := "Payment Successful"
	intro := fmt.Sprintf("We have successfully received your payment of ₹%d for %s.", amountINR, planName)
	body := fmt.Sprintf(`
	<div style="background-color: #F7F6FD; border: 1px solid #E4E1F1; border-radius: 8px; padding: 20px; margin: 20px 0;">
		<table width="100%%" border="0" cellspacing="0" cellpadding="6" style="font-size: 14px;">
			<tr>
				<td style="color: #77758F;">Payment ID:</td>
				<td align="right" style="font-family: monospace; font-weight: 700; color: #17162F;">%s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Account:</td>
				<td align="right" style="font-weight: 700; color: #17162F;">%s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Plan:</td>
				<td align="right" style="font-weight: 700; color: #17162F;">%s</td>
			</tr>
			<tr>
				<td style="color: #77758F;">Amount Paid:</td>
				<td align="right" style="font-weight: 800; color: #16A34A;">₹%d</td>
			</tr>
		</table>
	</div>`, paymentID, companyName, planName, amountINR)

	return Email{
		To:      to,
		Subject: fmt.Sprintf("StreamView Payment Receipt - ₹%d", amountINR),
		Text:    fmt.Sprintf("Payment of ₹%d received for StreamView %s (Payment ID: %s).", amountINR, planName, paymentID),
		HTML:    wrapEmailTemplate(heading, intro, body, "View Invoices", "https://app.streamview.cloud/settings"),
	}
}

// BuildPaymentFailedEmail constructs a payment failure alert.
func BuildPaymentFailedEmail(to, companyName, planName, retryURL string) Email {
	heading := "Payment Failed"
	intro := fmt.Sprintf("We could not process the renewal payment for your %s plan on workspace %s.", planName, companyName)
	body := `
	<div style="background-color: #FEE2E2; border-left: 4px solid #E5484D; padding: 14px 16px; margin: 20px 0; font-size: 13px; color: #B91C1C;">
		Your account is currently in a <strong>grace period</strong>. Please update your payment method to ensure uninterrupted processing of your streaming materialized views.
	</div>`

	return Email{
		To:      to,
		Subject: "Action Required: Payment failed for StreamView",
		Text:    fmt.Sprintf("Payment for your StreamView %s subscription failed. Please update your billing details: %s", planName, retryURL),
		HTML:    wrapEmailTemplate(heading, intro, body, "Update Payment Method", retryURL),
	}
}

// BuildSubscriptionCanceledEmail constructs a subscription cancellation notice.
func BuildSubscriptionCanceledEmail(to, companyName, planName, accessUntil string) Email {
	heading := "Subscription Canceled"
	intro := fmt.Sprintf("Your %s subscription for workspace %s has been scheduled for cancellation.", planName, companyName)
	body := fmt.Sprintf(`
	<div style="background-color: #FEF3C7; border-left: 4px solid #F59E0B; padding: 14px 16px; margin: 20px 0; font-size: 13px; color: #B45309;">
		You will retain access to %s features until <strong>%s</strong>. After this date, your workspace will revert to the Free Developer tier.
	</div>`, planName, accessUntil)

	return Email{
		To:      to,
		Subject: "StreamView Subscription Canceled",
		Text:    fmt.Sprintf("Your %s subscription has been canceled. You have access until %s.", planName, accessUntil),
		HTML:    wrapEmailTemplate(heading, intro, body, "Review Plans", "https://app.streamview.cloud/pricing"),
	}
}
