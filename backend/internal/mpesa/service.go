package mpesa

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/pkg/paymentmatch"
)

// Service orchestrates M-Pesa operations.
type Service struct {
	client   *Client
	creds    CredentialsStore
	payments PaymentRepository
	invoices InvoiceRepository
	subs     SubscriptionRepository
}

// Status describes the current M-Pesa setup.
type Status struct {
	Configured  bool            `json:"configured"`
	Environment string          `json:"environment"`
	Credentials CredentialState `json:"credentials"`
}

// PaymentRepository is a minimal interface for payment operations.
type PaymentRepository interface {
	Create(ctx context.Context, p *models.Payment) (*models.Payment, error)
	GetByReference(ctx context.Context, reference, method string) (*models.Payment, error)
	MarkCompleted(ctx context.Context, id uint64) error
	MarkFailed(ctx context.Context, id uint64) error
}

// InvoiceRepository is a minimal interface for invoice operations.
type InvoiceRepository interface {
	GetByID(ctx context.Context, id uint64) (*models.Invoice, error)
	MarkPaid(ctx context.Context, id uint64) error
}

// SubscriptionRepository is a minimal interface for subscription operations.
type SubscriptionRepository interface {
	Get(ctx context.Context, id uint64) (*models.Subscription, error)
	Activate(ctx context.Context, subID uint64) (*models.Subscription, error)
}

// NewService creates an M-Pesa service.
func NewService(client *Client, creds CredentialsStore, payments PaymentRepository, invoices InvoiceRepository, subs SubscriptionRepository) *Service {
	return &Service{client: client, creds: creds, payments: payments, invoices: invoices, subs: subs}
}

// loadCredentials copies saved credentials into the client. When nothing is
// saved yet, the values from config stay in place.
func (s *Service) loadCredentials(ctx context.Context) error {
	if s.creds == nil {
		return nil
	}
	c, err := s.creds.Get(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Keep the cached token when the saved values did not change.
	key, secret, shortcode, passkey := s.client.Credentials()
	if key == c.ConsumerKey && secret == c.ConsumerSecret &&
		shortcode == c.Shortcode && passkey == c.Passkey {
		return nil
	}
	s.client.SetCredentials(c.ConsumerKey, c.ConsumerSecret, c.Shortcode, c.Passkey)
	return nil
}

// Configure stores credentials and updates the client. No restart is needed.
func (s *Service) Configure(ctx context.Context, key, secret, shortcode, passkey string) error {
	if s.creds != nil {
		if err := s.creds.Save(ctx, key, secret, shortcode, passkey); err != nil {
			return err
		}
	}
	s.client.SetCredentials(key, secret, shortcode, passkey)
	return nil
}

// Status reports which values are set and whether the gateway is ready.
func (s *Service) Status(ctx context.Context) Status {
	_ = s.loadCredentials(ctx)
	return Status{
		Configured:  s.client.Configured(),
		Environment: s.client.Environment(),
		Credentials: s.client.CredentialState(),
	}
}

// TestConnection fetches a token with the saved credentials.
func (s *Service) TestConnection(ctx context.Context) error {
	if err := s.loadCredentials(ctx); err != nil {
		return err
	}
	return s.client.Authenticate(ctx)
}

// STKPush initiates an STK Push payment request and records a pending payment.
func (s *Service) STKPush(ctx context.Context, invoiceID uint64, phoneNumber string, amount float64) (*STKPushResponse, error) {
	if err := s.loadCredentials(ctx); err != nil {
		return nil, err
	}

	inv, err := s.invoices.GetByID(ctx, invoiceID)
	if err != nil {
		return nil, err
	}

	// Only the invoice amount can be paid, so a STK request cannot underpay it.
	amount, err = paymentmatch.CheckRequestedAmount(inv.Amount, amount)
	if err != nil {
		return nil, err
	}

	req := STKPushRequest{
		Amount:           amount,
		PhoneNumber:      phoneNumber,
		AccountReference: fmt.Sprintf("INV-%d", invoiceID),
		TransactionDesc:  "Internet subscription payment",
	}
	resp, err := s.client.InitiateSTKPush(ctx, req)
	if err != nil {
		return nil, err
	}

	// Record a pending payment so the callback can be matched.
	_, _ = s.payments.Create(ctx, &models.Payment{
		InvoiceID:  invoiceID,
		CustomerID: inv.CustomerID,
		Amount:     amount,
		Currency:   "KES",
		Method:     payments.PaymentMethodMPesa,
		Reference:  resp.CheckoutRequestID,
		Status:     payments.StatusPending,
	})

	return resp, nil
}

// ProcessCallback handles M-Pesa payment callbacks idempotently.
func (s *Service) ProcessCallback(ctx context.Context, body []byte) error {
	payment, err := s.client.ParseCallback(body)
	if err != nil {
		return err
	}

	// Find the payment by reference
	p, err := s.payments.GetByReference(ctx, payment.Reference, payments.PaymentMethodMPesa)
	if err != nil {
		return err
	}

	if p.Status == payments.StatusCompleted {
		return nil // idempotent
	}

	if payment.Status == payments.StatusCompleted {
		// A valid secret is not enough: the amount and invoice must match the
		// pending payment before the invoice is marked paid.
		if err := paymentmatch.Verify(p.Amount, p.InvoiceID, payment.Amount, payment.AccountReference); err != nil {
			return err
		}

		if err := s.payments.MarkCompleted(ctx, p.ID); err != nil {
			return err
		}

		inv, err := s.invoices.GetByID(ctx, p.InvoiceID)
		if err != nil {
			return err
		}
		if inv.Status != "PAID" {
			if err := s.invoices.MarkPaid(ctx, inv.ID); err != nil {
				return err
			}
		}
		if _, err := s.subs.Activate(ctx, inv.SubscriptionID); err != nil {
			return err
		}
	} else {
		if err := s.payments.MarkFailed(ctx, p.ID); err != nil {
			return err
		}
	}

	return nil
}
