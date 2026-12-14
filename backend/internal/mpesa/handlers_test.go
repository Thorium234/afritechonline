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
	getCalls int
}

func (f *fakePaymentRepo) Create(ctx context.Context, p *models.Payment) (*models.Payment, error) {
	return p, nil
}

func (f *fakePaymentRepo) GetByReference(ctx context.Context, reference, method string) (*models.Payment, error) {
	f.getCalls++
	return &models.Payment{ID: 1, InvoiceID: 10, Status: payments.StatusPending}, nil
}

func (f *fakePaymentRepo) MarkCompleted(ctx context.Context, id uint64) error {
	return nil
}

func (f *fakePaymentRepo) MarkFailed(ctx context.Context, id uint64) error {
	return nil
}

type fakeInvoiceRepo struct{}

func (f *fakeInvoiceRepo) GetByID(ctx context.Context, id uint64) (*models.Invoice, error) {
	return &models.Invoice{ID: 10, SubscriptionID: 20, Status: "PENDING"}, nil
}

func (f *fakeInvoiceRepo) MarkPaid(ctx context.Context, id uint64) error {
	return nil
}

type fakeSubRepo struct{}

func (f *fakeSubRepo) Get(ctx context.Context, id uint64) (*models.Subscription, error) {
	return &models.Subscription{ID: 20}, nil
}

func (f *fakeSubRepo) Activate(ctx context.Context, subID uint64) (*models.Subscription, error) {
	return &models.Subscription{ID: subID, Status: "ACTIVE"}, nil
}

func testHandler(secret string) (*Handler, *fakePaymentRepo) {
	pay := &fakePaymentRepo{}
	svc := NewService(NewClient(&Config{}), pay, &fakeInvoiceRepo{}, &fakeSubRepo{})
	return NewHandler(svc, secret), pay
}

const validCallbackBody = `{"Body":{"stkCallback":{"CheckoutRequestID":"ws_CO_123","ResultCode":0}}}`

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
	h, pay := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, pay.getCalls)
}

func TestMpesaCallbackAcceptsValidQuerySecret(t *testing.T) {
	h, pay := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "", "topsecret")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, pay.getCalls)
}

func TestMpesaCallbackRejectsForgedSecret(t *testing.T) {
	h, pay := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "wrong-secret", "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, 0, pay.getCalls)
}

func TestMpesaCallbackRejectsMissingSecret(t *testing.T) {
	h, pay := testHandler("topsecret")

	w := performCallback(h, validCallbackBody, "", "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, 0, pay.getCalls)
}

func TestMpesaCallbackRejectsWhenSecretNotConfigured(t *testing.T) {
	h, pay := testHandler("")

	w := performCallback(h, validCallbackBody, "topsecret", "")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, 0, pay.getCalls)
}
