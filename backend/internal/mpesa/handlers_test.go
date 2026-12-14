package mpesa

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func testHandlerWithClient(client *Client, secret string) (*Handler, *fakePaymentRepo, *fakeInvoiceRepo) {
	pay := newFakePaymentRepo()
	inv := &fakeInvoiceRepo{}
	svc := NewService(client, nil, pay, inv, &fakeSubRepo{})
	return NewHandler(svc, secret), pay, inv
}

func testHandler(secret string) (*Handler, *fakePaymentRepo, *fakeInvoiceRepo) {
	return testHandlerWithClient(NewClient(&Config{}), secret)
}

// roundTripperFunc is a test transport that answers without a network call.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func configuredClient() *Client {
	return NewClient(&Config{
		ConsumerKey:    "key",
		ConsumerSecret: "secret",
		Shortcode:      "123456",
		Passkey:        "passkey",
		Environment:    "production",
	})
}

func performMpesaRequest(h *Handler, method, target, body string, handle func(*gin.Context)) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	handle(c)
	return w
}

type statusBody struct {
	Data struct {
		Configured  bool   `json:"configured"`
		Environment string `json:"environment"`
		Credentials struct {
			ConsumerKey    bool `json:"consumer_key"`
			ConsumerSecret bool `json:"consumer_secret"`
			Shortcode      bool `json:"shortcode"`
			Passkey        bool `json:"passkey"`
		} `json:"credentials"`
	} `json:"data"`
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

func TestMpesaStatusReportsEveryFieldWhenSet(t *testing.T) {
	h, _, _ := testHandlerWithClient(configuredClient(), "topsecret")

	w := performMpesaRequest(h, http.MethodGet, "/api/v1/payments/mpesa/status", "", h.Status)

	assert.Equal(t, http.StatusOK, w.Code)
	var body statusBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Data.Configured)
	assert.Equal(t, "production", body.Data.Environment)
	assert.True(t, body.Data.Credentials.ConsumerKey)
	assert.True(t, body.Data.Credentials.ConsumerSecret)
	assert.True(t, body.Data.Credentials.Shortcode)
	assert.True(t, body.Data.Credentials.Passkey)
}

func TestMpesaStatusReportsMissingFields(t *testing.T) {
	h, _, _ := testHandlerWithClient(NewClient(&Config{ConsumerKey: "key"}), "topsecret")

	w := performMpesaRequest(h, http.MethodGet, "/api/v1/payments/mpesa/status", "", h.Status)

	assert.Equal(t, http.StatusOK, w.Code)
	var body statusBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.False(t, body.Data.Configured)
	assert.Equal(t, "sandbox", body.Data.Environment)
	assert.True(t, body.Data.Credentials.ConsumerKey)
	assert.False(t, body.Data.Credentials.ConsumerSecret)
	assert.False(t, body.Data.Credentials.Shortcode)
	assert.False(t, body.Data.Credentials.Passkey)
}

func TestMpesaTestConnectionReturns503WithoutCredentials(t *testing.T) {
	h, _, _ := testHandler("topsecret")

	w := performMpesaRequest(h, http.MethodPost, "/api/v1/payments/mpesa/test", "", h.TestConnection)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "mpesa credentials not configured")
}

func TestMpesaTestConnectionFetchesTokenWithCurrentCredentials(t *testing.T) {
	client := configuredClient()
	var gotKey, gotSecret string
	client.httpClient = &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		gotKey, gotSecret, _ = r.BasicAuth()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"access_token":"token-1","expires_in":3599}`)),
		}, nil
	})}
	h, _, _ := testHandlerWithClient(client, "topsecret")

	w := performMpesaRequest(h, http.MethodPost, "/api/v1/payments/mpesa/test", "", h.TestConnection)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "connection successful")
	assert.Equal(t, "key", gotKey)
	assert.Equal(t, "secret", gotSecret)
}

type fakeCredsStore struct {
	saved     *StoredCredentials
	saveCalls int
}

func (f *fakeCredsStore) Get(ctx context.Context) (*StoredCredentials, error) {
	if f.saved == nil {
		return nil, sql.ErrNoRows
	}
	return f.saved, nil
}

func (f *fakeCredsStore) Save(ctx context.Context, key, secret, shortcode, passkey string) error {
	f.saveCalls++
	f.saved = &StoredCredentials{ConsumerKey: key, ConsumerSecret: secret, Shortcode: shortcode, Passkey: passkey}
	return nil
}

func TestMpesaSaveCredentialsThenStatusAndTest(t *testing.T) {
	client := NewClient(&Config{})
	store := &fakeCredsStore{}
	var gotKey, gotSecret string
	client.httpClient = &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		gotKey, gotSecret, _ = r.BasicAuth()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"access_token":"token-1","expires_in":3599}`)),
		}, nil
	})}
	svc := NewService(client, store, newFakePaymentRepo(), &fakeInvoiceRepo{}, &fakeSubRepo{})
	h := NewHandler(svc, "topsecret")

	saved := `{"consumer_key":"key","consumer_secret":"secret","shortcode":"174379","passkey":"passkey"}`
	w := performMpesaRequest(h, http.MethodPost, "/api/v1/payments/mpesa/credentials", saved, h.SaveCredentials)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, store.saveCalls)

	w = performMpesaRequest(h, http.MethodGet, "/api/v1/payments/mpesa/status", "", h.Status)
	assert.Equal(t, http.StatusOK, w.Code)
	var body statusBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.True(t, body.Data.Configured)
	assert.True(t, body.Data.Credentials.ConsumerKey)
	assert.True(t, body.Data.Credentials.ConsumerSecret)
	assert.True(t, body.Data.Credentials.Shortcode)
	assert.True(t, body.Data.Credentials.Passkey)

	w = performMpesaRequest(h, http.MethodPost, "/api/v1/payments/mpesa/test", "", h.TestConnection)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "connection successful")
	assert.Equal(t, "key", gotKey)
	assert.Equal(t, "secret", gotSecret)
}

func TestMpesaTestConnectionReturns400WhenGatewayRejects(t *testing.T) {
	client := configuredClient()
	client.httpClient = &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("invalid consumer key")),
		}, nil
	})}
	h, _, _ := testHandlerWithClient(client, "topsecret")

	w := performMpesaRequest(h, http.MethodPost, "/api/v1/payments/mpesa/test", "", h.TestConnection)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
