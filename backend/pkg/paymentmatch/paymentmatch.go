// Package paymentmatch checks callback payment details against the pending payment.
package paymentmatch

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ReferencePrefix is the account reference sent to payment providers.
const ReferencePrefix = "INV-"

var (
	// ErrAmountMissing means the callback did not include an amount.
	ErrAmountMissing = errors.New("callback does not include an amount")
	// ErrAmountMismatch means the callback amount does not equal the pending amount.
	ErrAmountMismatch = errors.New("callback amount does not match the pending payment")
	// ErrInvoiceMismatch means the callback invoice reference does not match the pending invoice.
	ErrInvoiceMismatch = errors.New("callback invoice reference does not match the pending payment")
	// ErrInvoiceAmountMismatch means the requested amount does not equal the invoice amount.
	ErrInvoiceAmountMismatch = errors.New("requested amount does not match the invoice amount")
)

// IsMismatch reports whether err comes from a failed payment check.
func IsMismatch(err error) bool {
	return errors.Is(err, ErrAmountMissing) ||
		errors.Is(err, ErrAmountMismatch) ||
		errors.Is(err, ErrInvoiceMismatch) ||
		errors.Is(err, ErrInvoiceAmountMismatch)
}

// InvoiceReference builds the account reference for an invoice.
func InvoiceReference(invoiceID uint64) string {
	return ReferencePrefix + strconv.FormatUint(invoiceID, 10)
}

// ParseInvoiceReference reads "INV-12", "INV12" or "12" and returns the invoice ID.
func ParseInvoiceReference(ref string) (uint64, bool) {
	ref = strings.ToUpper(strings.TrimSpace(ref))
	ref = strings.TrimPrefix(ref, strings.TrimSuffix(ReferencePrefix, "-"))
	ref = strings.TrimPrefix(ref, "-")
	if ref == "" {
		return 0, false
	}
	id, err := strconv.ParseUint(ref, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

// AmountMatches reports whether two money amounts are equal to the nearest cent.
func AmountMatches(expected, actual float64) bool {
	return math.Abs(expected-actual) < 0.01
}

// Verify checks the callback amount and invoice reference against the pending payment.
// An empty callback reference is accepted because the payment is already matched by reference.
func Verify(pendingAmount float64, pendingInvoiceID uint64, callbackAmount float64, callbackReference string) error {
	if callbackAmount <= 0 {
		return ErrAmountMissing
	}
	if !AmountMatches(pendingAmount, callbackAmount) {
		return fmt.Errorf("%w: expected %.2f, got %.2f", ErrAmountMismatch, pendingAmount, callbackAmount)
	}
	if strings.TrimSpace(callbackReference) != "" {
		id, ok := ParseInvoiceReference(callbackReference)
		if !ok || id != pendingInvoiceID {
			return fmt.Errorf("%w: expected %s, got %s", ErrInvoiceMismatch, InvoiceReference(pendingInvoiceID), callbackReference)
		}
	}
	return nil
}

// CheckRequestedAmount makes sure a payment request uses the invoice amount.
// A zero amount means "use the invoice amount".
func CheckRequestedAmount(invoiceAmount, requested float64) (float64, error) {
	if requested <= 0 {
		return invoiceAmount, nil
	}
	if !AmountMatches(invoiceAmount, requested) {
		return 0, fmt.Errorf("%w: expected %.2f, got %.2f", ErrInvoiceAmountMismatch, invoiceAmount, requested)
	}
	return requested, nil
}
