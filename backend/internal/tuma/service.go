package tuma

import (
	"context"

	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/pkg/paymentmatch"
)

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

// Service orchestrates Tuma operations.
type Service struct {
	client      *Client
	creds       CredentialsStore
	payments    PaymentRepository
	invoices    InvoiceRepository
	subs        SubscriptionRepository
	callbackURL string
}

// NewService creates a Tuma service.
func NewService(client *Client, creds CredentialsStore, payments PaymentRepository, invoices InvoiceRepository, subs SubscriptionRepository, callbackURL string) *Service {
	return &Service{client: client, creds: creds, payments: payments, invoices: invoices, subs: subs, callbackURL: callbackURL}
}

// loadCredentials ensures the client has credentials from storage.
func (s *Service) loadCredentials(ctx context.Context) error {
	if s.creds == nil {
		return nil
	}
	c, err := s.creds.Get(ctx)
	if err != nil {
		return err
	}
	// Keep the cached token when the saved values did not change.
	email, apiKey := s.client.Credentials()
	if email == c.BusinessEmail && apiKey == c.APIKey {
		return nil
	}
	s.client.SetCredentials(c.BusinessEmail, c.APIKey)
	return nil
}

// Configure stores credentials and updates the client.
func (s *Service) Configure(ctx context.Context, email, apiKey string) error {
	if s.creds != nil {
		if err := s.creds.Save(ctx, email, apiKey); err != nil {
			return err
		}
	}
	s.client.SetCredentials(email, apiKey)
	return nil
}

// Credentials returns stored credentials (API key masked).
func (s *Service) Credentials(ctx context.Context) (*Credentials, error) {
	if s.creds == nil {
		email, key := s.client.Credentials()
		return &Credentials{BusinessEmail: email, APIKey: mask(key)}, nil
	}
	c, err := s.creds.Get(ctx)
	if err != nil {
		return nil, err
	}
	c.APIKey = mask(c.APIKey)
	return c, nil
}

// TestConnection verifies stored credentials.
func (s *Service) TestConnection(ctx context.Context) error {
	if err := s.loadCredentials(ctx); err != nil {
		return err
	}
	return s.client.Authenticate(ctx)
}

// STKPush initiates a Tuma STK Push payment request and records a pending payment.
func (s *Service) STKPush(ctx context.Context, invoiceID uint64, phoneNumber string, amount float64, description string) (*STKPushResponse, error) {
	if err := s.loadCredentials(ctx); err != nil {
		return nil, err
	}

	inv, err := s.invoices.GetByID(ctx, invoiceID)
	if err != nil {
		return nil, err
	}

	// Only the invoice amount can be paid, so an STK request cannot underpay it.
	amount, err = paymentmatch.CheckRequestedAmount(inv.Amount, amount)
	if err != nil {
		return nil, err
	}

	if description == "" {
		description = "Internet subscription payment"
	}

	req := STKPushRequest{
		Amount:      amount,
		Phone:       phoneNumber,
		CallbackURL: s.callbackURL,
		Description: description,
	}
	resp, err := s.client.InitiateSTKPush(ctx, req)
	if err != nil {
		return nil, err
	}

	_, _ = s.payments.Create(ctx, &models.Payment{
		InvoiceID:  invoiceID,
		CustomerID: inv.CustomerID,
		Amount:     amount,
		Currency:   "KES",
		Method:     payments.PaymentMethodTuma,
		Reference:  resp.Data.CheckoutRequestID,
		Status:     payments.StatusPending,
	})

	return resp, nil
}

// ProcessCallback handles Tuma payment callbacks idempotently.
func (s *Service) ProcessCallback(ctx context.Context, body []byte) error {
	cb, err := s.client.ParseCallback(body)
	if err != nil {
		return err
	}

	status := payments.StatusCompleted
	if cb.ResultCode != 0 || cb.Status != "completed" {
		status = payments.StatusFailed
	}

	reference := cb.CheckoutRequestID
	if reference == "" {
		reference = cb.MerchantRequestID
	}

	p, err := s.payments.GetByReference(ctx, reference, payments.PaymentMethodTuma)
	if err != nil {
		return err
	}

	if p.Status == payments.StatusCompleted {
		return nil // idempotent
	}

	if status == payments.StatusCompleted {
		// A valid secret is not enough: the amount and invoice must match the
		// pending payment before the invoice is marked paid.
		if err := paymentmatch.Verify(p.Amount, p.InvoiceID, cb.Amount, cb.InvoiceReferenceString()); err != nil {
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

func mask(key string) string {
	if len(key) <= 6 {
		return "****"
	}
	return key[:3] + "..." + key[len(key)-3:]
}
