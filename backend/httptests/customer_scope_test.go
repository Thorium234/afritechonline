package httptests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/Thorium234/afritechonline/backend/internal/invoices"
	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/internal/subscriptions"
	"github.com/Thorium234/afritechonline/backend/middleware"
)

type fakeSubStore struct {
	rows             []*models.Subscription
	listCalled       bool
	scopedCustomerID uint64
}

func (f *fakeSubStore) Create(ctx context.Context, s *models.Subscription) (*models.Subscription, error) {
	return s, nil
}

func (f *fakeSubStore) GetByID(ctx context.Context, id uint64) (*models.Subscription, error) {
	for _, s := range f.rows {
		if s.ID == id {
			return s, nil
		}
	}
	return nil, subscriptions.ErrNotFound
}

func (f *fakeSubStore) List(ctx context.Context, customerID uint64, status string, limit, offset int) ([]*models.Subscription, int64, error) {
	f.listCalled = true
	f.scopedCustomerID = customerID
	var out []*models.Subscription
	for _, s := range f.rows {
		if customerID == 0 || s.CustomerID == customerID {
			out = append(out, s)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeSubStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}

func (f *fakeSubStore) ListExpired(ctx context.Context, cutoff time.Time) ([]uint64, error) {
	return nil, nil
}

type fakeInvoiceStore struct {
	rows             []*models.Invoice
	listCalled       bool
	scopedCustomerID uint64
}

func (f *fakeInvoiceStore) NextNumber(ctx context.Context) (string, error) {
	return "INV-TEST-000001", nil
}

func (f *fakeInvoiceStore) Create(ctx context.Context, inv *models.Invoice) (*models.Invoice, error) {
	return inv, nil
}

func (f *fakeInvoiceStore) GetByID(ctx context.Context, id uint64) (*models.Invoice, error) {
	for _, inv := range f.rows {
		if inv.ID == id {
			return inv, nil
		}
	}
	return nil, invoices.ErrNotFound
}

func (f *fakeInvoiceStore) GetBySubscription(ctx context.Context, subID uint64) (*models.Invoice, error) {
	return nil, invoices.ErrNotFound
}

func (f *fakeInvoiceStore) List(ctx context.Context, customerID uint64, status string, limit, offset int) ([]*models.Invoice, int64, error) {
	f.listCalled = true
	f.scopedCustomerID = customerID
	var out []*models.Invoice
	for _, inv := range f.rows {
		if customerID == 0 || inv.CustomerID == customerID {
			out = append(out, inv)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeInvoiceStore) MarkPaid(ctx context.Context, id uint64) error {
	return nil
}

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

type fakePaymentStore struct {
	rows             []*models.Payment
	listCalled       bool
	scopedCustomerID uint64
}

func (f *fakePaymentStore) Create(ctx context.Context, p *models.Payment) (*models.Payment, error) {
	return p, nil
}

func (f *fakePaymentStore) GetByID(ctx context.Context, id uint64) (*models.Payment, error) {
	for _, p := range f.rows {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, payments.ErrNotFound
}

func (f *fakePaymentStore) List(ctx context.Context, customerID uint64, status string, limit, offset int) ([]*models.Payment, int64, error) {
	f.listCalled = true
	f.scopedCustomerID = customerID
	var out []*models.Payment
	for _, p := range f.rows {
		if customerID == 0 || p.CustomerID == customerID {
			out = append(out, p)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakePaymentStore) MarkCompleted(ctx context.Context, id uint64) error {
	return nil
}

func (f *fakePaymentStore) MarkFailed(ctx context.Context, id uint64) error {
	return nil
}

func (f *fakePaymentStore) Begin(ctx context.Context) (payments.Tx, error) {
	return fakeTx{}, nil
}

func (f *fakePaymentStore) WithTx(tx payments.Tx) payments.PaymentStore {
	return f
}

type fakeLookup struct {
	customers map[uint64]*models.Customer
}

func (f *fakeLookup) GetByUserID(ctx context.Context, userID uint64) (*models.Customer, error) {
	if c, ok := f.customers[userID]; ok {
		return c, nil
	}
	return nil, errors.New("customer account is not linked")
}

func newScopedServer(subs *fakeSubStore, invs *fakeInvoiceStore, pays *fakePaymentStore, lookup *fakeLookup) *gin.Engine {
	gin.SetMode(gin.TestMode)
	subHandler := subscriptions.NewHandler(subscriptions.NewService(subs, nil, nil))
	invoiceHandler := invoices.NewHandler(invoices.NewService(invs, nil))
	paymentHandler := payments.NewHandler(payments.NewService(pays, nil, nil))

	r := gin.New()
	// Stand-in for the auth middleware: it sets the user identity used by CustomerScope.
	r.Use(func(c *gin.Context) {
		if raw := c.GetHeader("X-Test-User"); raw != "" {
			if id, err := strconv.ParseUint(raw, 10, 64); err == nil {
				c.Set("userID", id)
			}
		}
		if role := c.GetHeader("X-Test-Role"); role != "" {
			c.Set("role", models.Role(role))
		}
		c.Next()
	})

	scoped := r.Group("")
	scoped.Use(middleware.CustomerScope(lookup))
	scoped.GET("/subscriptions", subHandler.List)
	scoped.GET("/subscriptions/:id", subHandler.Get)
	scoped.GET("/invoices", invoiceHandler.List)
	scoped.GET("/invoices/:id", invoiceHandler.Get)
	scoped.GET("/payments", paymentHandler.List)
	scoped.GET("/payments/:id", paymentHandler.Get)
	return r
}

func perform(r *gin.Engine, method, target, userID, role string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("X-Test-User", userID)
	req.Header.Set("X-Test-Role", role)
	r.ServeHTTP(w, req)
	return w
}

func testSubRows() []*models.Subscription {
	return []*models.Subscription{
		{ID: 10, CustomerID: 1, Status: subscriptions.StatusActive},
		{ID: 11, CustomerID: 2, Status: subscriptions.StatusActive},
	}
}

func testInvoiceRows() []*models.Invoice {
	return []*models.Invoice{
		{ID: 20, InvoiceNo: "INV-1", CustomerID: 1, Status: invoices.StatusPending},
		{ID: 21, InvoiceNo: "INV-2", CustomerID: 2, Status: invoices.StatusPending},
	}
}

func testPaymentRows() []*models.Payment {
	return []*models.Payment{
		{ID: 30, CustomerID: 1, Status: payments.StatusPending},
		{ID: 31, CustomerID: 2, Status: payments.StatusPending},
	}
}

func customerLookup() *fakeLookup {
	return &fakeLookup{customers: map[uint64]*models.Customer{1: {ID: 1}}}
}

func TestHTTPCustomerListCannotSeeAnotherCustomer(t *testing.T) {
	subs := &fakeSubStore{rows: testSubRows()}
	r := newScopedServer(subs, &fakeInvoiceStore{}, &fakePaymentStore{}, customerLookup())

	// Login 1 is linked to customer 1 but asks for customer 2's list.
	w := perform(r, http.MethodGet, "/subscriptions?customer_id=2", "1", string(models.RoleCustomer))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, subs.listCalled)
	assert.Equal(t, uint64(1), subs.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.NotContains(t, w.Body.String(), `"customer_id":2`)
}

func TestHTTPCustomerInvoiceListCannotSeeAnotherCustomer(t *testing.T) {
	invs := &fakeInvoiceStore{rows: testInvoiceRows()}
	r := newScopedServer(&fakeSubStore{}, invs, &fakePaymentStore{}, customerLookup())

	w := perform(r, http.MethodGet, "/invoices?customer_id=2", "1", string(models.RoleCustomer))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, invs.listCalled)
	assert.Equal(t, uint64(1), invs.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.NotContains(t, w.Body.String(), `"customer_id":2`)
}

func TestHTTPCustomerPaymentListCannotSeeAnotherCustomer(t *testing.T) {
	pays := &fakePaymentStore{rows: testPaymentRows()}
	r := newScopedServer(&fakeSubStore{}, &fakeInvoiceStore{}, pays, customerLookup())

	w := perform(r, http.MethodGet, "/payments?customer_id=2", "1", string(models.RoleCustomer))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, pays.listCalled)
	assert.Equal(t, uint64(1), pays.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.NotContains(t, w.Body.String(), `"customer_id":2`)
}

func TestHTTPCustomerCannotGetAnotherCustomerRecord(t *testing.T) {
	r := newScopedServer(
		&fakeSubStore{rows: testSubRows()},
		&fakeInvoiceStore{rows: testInvoiceRows()},
		&fakePaymentStore{rows: testPaymentRows()},
		customerLookup(),
	)

	cases := []struct {
		other string
		own   string
	}{
		{other: "/subscriptions/11", own: "/subscriptions/10"},
		{other: "/invoices/21", own: "/invoices/20"},
		{other: "/payments/31", own: "/payments/30"},
	}

	for _, tc := range cases {
		w := perform(r, http.MethodGet, tc.other, "1", string(models.RoleCustomer))
		assert.Equal(t, http.StatusNotFound, w.Code, "other customer record: %s", tc.other)

		w = perform(r, http.MethodGet, tc.own, "1", string(models.RoleCustomer))
		assert.Equal(t, http.StatusOK, w.Code, "own record: %s", tc.own)
	}
}

func TestHTTPUnlinkedCustomerLoginIsBlocked(t *testing.T) {
	subs := &fakeSubStore{rows: testSubRows()}
	r := newScopedServer(subs, &fakeInvoiceStore{}, &fakePaymentStore{}, customerLookup())

	w := perform(r, http.MethodGet, "/subscriptions", "99", string(models.RoleCustomer))
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.False(t, subs.listCalled)
}

func TestHTTPStaffCanSeeAllCustomers(t *testing.T) {
	subs := &fakeSubStore{rows: testSubRows()}
	r := newScopedServer(subs, &fakeInvoiceStore{}, &fakePaymentStore{}, customerLookup())

	w := perform(r, http.MethodGet, "/subscriptions", "5", string(models.RoleStaff))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, uint64(0), subs.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.Contains(t, w.Body.String(), `"customer_id":2`)
}
