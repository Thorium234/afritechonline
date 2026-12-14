package mpesa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/pkg/callbackauth"
)

type fakePaymentRepo struct {
	getCalls  int
	completed int
	failed    int
	payment   *models.Payment
}

func newFakePaymentRepo() *fakePaymentRepo {
	return &fakePaymentRepo{payment: &models.Payment{
		ID:        1,
		InvoiceID: 10,
		Amount:    1500,
		Status:    payments.StatusPending,
	}}
}

func (f *fakePaymentRepo) Create(ctx context.Context, p *models.Payment) (*models.Payment, error) {
	return p, nil
}

func (f *fakePaymentRepo) GetByReference(ctx context.Context, reference, method string) (*models.Payment, error) {
	f.getCalls++
	return f.payment, nil
}

func (f *fakePaymentRepo) MarkCompleted(ctx context.Context, id uint64) error {
	f.completed++
	return nil
}

func (f *fakePaymentRepo) MarkFailed(ctx context.Context, id uint64) error {
	f.failed++
	return nil
}

type fakeInvoiceRepo struct {
	paid int
}

func (f *fakeInvoiceRepo) GetByID(ctx context.Context, id uint64) (*models.Invoice, error) {
	return &models.Invoice{ID: id, SubscriptionID: 20, Amount: 1500, Status: "PENDING"}, nil
}

func (f *fakeInvoiceRepo) MarkPaid(ctx context.Context, id uint64) error {
	f.paid++
	return nil
}

type fakeSubRepo struct{}

func (f *fakeSubRepo) Get(ctx context.Context, id uint64) (*models.Subscription, error) {
	return &models.Subscription{ID: 20}, nil
}

func (f *fakeSubRepo) Activate(ctx context.Context, subID uint64) (*models.Subscription, error) {
	return &models.Subscription{ID: subID, Status: "ACTIVE"}, nil
}

func testHandler(secret string) (*Handler, *fakePaymentRepo, *fakeInvoiceRepo) {
	pay := newFakePaymentRepo()
	inv := &fakeInvoiceRepo{}
	svc := NewService(NewClient(&Config{}), pay, inv, &fakeSubRepo{})
	return NewHandler(svc, secret), pay, inv
}

const validCallbackBody = `{"Body":{"stkCallback":{"CheckoutRequestID":"ws_CO_123","ResultCode":0,"CallbackMetadata":{"Item":[{"Name":"Amount","Value":1500},{"Name":"AccountReference","Value":"INV-10"}]}}}}`

const underpaidCallbackBody = `{"Body":{"stkCallback":{"CheckoutRequestID":"ws_CO_123","ResultCode":0,"CallbackMetadata":{"Item":[{"Name":"Amount","Value":100},{"Name":"AccountReference","Value":"INV-10"}]}}}}`

const wrongInvoiceCallbackBody = `{"Body":{"stkCallback":{"CheckoutRequestID":"ws_CO_123","ResultCode":0,"CallbackMetadata":{"Item":[{"Name":"Amount","Value":1500},{"Name":"AccountReference","Value":"INV-99"}]}}}}`

func performCallback(h *Handler, body, headerSecret, querySecret string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	target := "/api/v1/payments/mpesa/callback"
	if querySecret != "" {
		target += "?secret=" + url.QueryEscape(querySecret)
	}
	c.Request = httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if headerSecret != "" {
		c.Request.Header.Set(callbackauth.HeaderName, headerSecret)
	}
	h.Callback(c)
	return w
}

func TestMpesaCallbackAcceptsValidHeaderSecret(t *testing.T) {
	h, pay, inv := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, pay.getCalls)
	assert.Equal(t, 1, pay.completed)
	assert.Equal(t, 1, inv.paid)
}

func TestMpesaCallbackAcceptsValidQuerySecret(t *testing.T) {
	h, pay, _ := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "", "topsecret")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, pay.getCalls)
	assert.Equal(t, 1, pay.completed)
}

func TestMpesaCallbackRejectsForgedSecret(t *testing.T) {
	h, pay, inv := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "wrong-secret", "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, 0, pay.getCalls)
	assert.Equal(t, 0, pay.completed)
	assert.Equal(t, 0, inv.paid)
}

func TestMpesaCallbackRejectsMissingSecret(t *testing.T) {
	h, pay, _ := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "", "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, 0, pay.getCalls)
}

func TestMpesaCallbackRejectsWhenSecretNotConfigured(t *testing.T) {
	h, pay, _ := testHandler("")

	w := performCallback(h, validCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, 0, pay.getCalls)
}

func TestMpesaCallbackRejectsUnderpayment(t *testing.T) {
	h, pay, inv := testHandler("topsecret")

	w := performCallback(h, underpaidCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, 0, pay.completed)
	assert.Equal(t, 0, inv.paid)
}

func TestMpesaSTKPushReturns503WithoutCredentials(t *testing.T) {
	h, pay, inv := testHandler("topsecret")
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"invoice_id":10,"phone_number":"254700000000","amount":1500}`
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/payments/mpesa/stkpush", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.STKPush(c)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "mpesa credentials not configured")
	assert.Equal(t, 0, pay.completed)
	assert.Equal(t, 0, inv.paid)
}

func TestMpesaCallbackRejectsWrongInvoiceReference(t *testing.T) {
	h, pay, inv := testHandler("topsecret")

	w := performCallback(h, wrongInvoiceCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, 0, pay.completed)
	assert.Equal(t, 0, inv.paid)
}
