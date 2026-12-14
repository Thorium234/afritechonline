package mpesa

import (
	"context"
	"fmt"

	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/pkg/paymentmatch"
)

// Service orchestrates M-Pesa operations.
type Service struct {
	client   *Client
	payments PaymentRepository
	invoices InvoiceRepository
	subs     SubscriptionRepository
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
func NewService(client *Client, payments PaymentRepository, invoices InvoiceRepository, subs SubscriptionRepository) *Service {
	return &Service{client: client, payments: payments, invoices: invoices, subs: subs}
}

// Configured reports whether the gateway can send STK push requests.
func (s *Service) Configured() bool {
	return s.client.Configured()
}

// CredentialState reports which credential values are set.
func (s *Service) CredentialState() CredentialState {
	return s.client.CredentialState()
}

// TestConnection fetches a token with the current credentials.
func (s *Service) TestConnection(ctx context.Context) error {
	return s.client.Authenticate(ctx)
}

// Environment returns the gateway environment, "sandbox" or "production".
func (s *Service) Environment() string {
	return s.client.Environment()
}

// STKPush initiates an STK Push payment request and records a pending payment.
func (s *Service) STKPush(ctx context.Context, invoiceID uint64, phoneNumber string, amount float64) (*STKPushResponse, error) {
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
