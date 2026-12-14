package paymentmatch

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVerifyAcceptsMatchingPayment(t *testing.T) {
	err := Verify(1500, 10, 1500, "INV-10")
	assert.NoError(t, err)
}

func TestVerifyAcceptsMissingInvoiceReference(t *testing.T) {
	err := Verify(1500, 10, 1500, "")
	assert.NoError(t, err)
}

func TestVerifyRejectsUnderpayment(t *testing.T) {
	err := Verify(1500, 10, 100, "INV-10")
	assert.True(t, errors.Is(err, ErrAmountMismatch))
}

func TestVerifyRejectsMissingAmount(t *testing.T) {
	err := Verify(1500, 10, 0, "INV-10")
	assert.True(t, errors.Is(err, ErrAmountMissing))
}

func TestVerifyRejectsWrongInvoice(t *testing.T) {
	err := Verify(1500, 10, 1500, "INV-99")
	assert.True(t, errors.Is(err, ErrInvoiceMismatch))
}

func TestVerifyRejectsUnreadableInvoiceReference(t *testing.T) {
	err := Verify(1500, 10, 1500, "anything")
	assert.True(t, errors.Is(err, ErrInvoiceMismatch))
}

func TestParseInvoiceReference(t *testing.T) {
	for _, ref := range []string{"INV-10", "inv-10", "INV10", "10"} {
		id, ok := ParseInvoiceReference(ref)
		assert.True(t, ok, ref)
		assert.Equal(t, uint64(10), id, ref)
	}
	_, ok := ParseInvoiceReference("")
	assert.False(t, ok)
}

func TestCheckRequestedAmount(t *testing.T) {
	amount, err := CheckRequestedAmount(1500, 0)
	assert.NoError(t, err)
	assert.Equal(t, 1500.0, amount)

	_, err = CheckRequestedAmount(1500, 100)
	assert.True(t, errors.Is(err, ErrInvoiceAmountMismatch))
}
