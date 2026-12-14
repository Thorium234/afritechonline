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

	"github.com/Thorium234/afritechonline/backend/internal/models"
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

type fakeLookup struct {
	customers map[uint64]*models.Customer
}

func (f *fakeLookup) GetByUserID(ctx context.Context, userID uint64) (*models.Customer, error) {
	if c, ok := f.customers[userID]; ok {
		return c, nil
	}
	return nil, errors.New("customer account is not linked")
}

func newScopedServer(store *fakeSubStore, lookup *fakeLookup) *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := subscriptions.NewHandler(subscriptions.NewService(store, nil, nil))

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
	scoped.GET("/subscriptions", handler.List)
	scoped.GET("/subscriptions/:id", handler.Get)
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

func testRows() []*models.Subscription {
	return []*models.Subscription{
		{ID: 10, CustomerID: 1, Status: subscriptions.StatusActive},
		{ID: 11, CustomerID: 2, Status: subscriptions.StatusActive},
	}
}

func TestHTTPCustomerListCannotSeeAnotherCustomer(t *testing.T) {
	store := &fakeSubStore{rows: testRows()}
	lookup := &fakeLookup{customers: map[uint64]*models.Customer{1: {ID: 1}}}
	r := newScopedServer(store, lookup)

	// Login 1 is linked to customer 1 but asks for customer 2's list.
	w := perform(r, http.MethodGet, "/subscriptions?customer_id=2", "1", string(models.RoleCustomer))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, store.listCalled)
	assert.Equal(t, uint64(1), store.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.NotContains(t, w.Body.String(), `"customer_id":2`)
}

func TestHTTPCustomerCannotGetAnotherCustomerRecord(t *testing.T) {
	store := &fakeSubStore{rows: testRows()}
	lookup := &fakeLookup{customers: map[uint64]*models.Customer{1: {ID: 1}}}
	r := newScopedServer(store, lookup)

	w := perform(r, http.MethodGet, "/subscriptions/11", "1", string(models.RoleCustomer))
	assert.Equal(t, http.StatusNotFound, w.Code)

	w = perform(r, http.MethodGet, "/subscriptions/10", "1", string(models.RoleCustomer))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestHTTPUnlinkedCustomerLoginIsBlocked(t *testing.T) {
	store := &fakeSubStore{rows: testRows()}
	lookup := &fakeLookup{customers: map[uint64]*models.Customer{1: {ID: 1}}}
	r := newScopedServer(store, lookup)

	w := perform(r, http.MethodGet, "/subscriptions", "99", string(models.RoleCustomer))
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.False(t, store.listCalled)
}

func TestHTTPStaffCanSeeAllCustomers(t *testing.T) {
	store := &fakeSubStore{rows: testRows()}
	lookup := &fakeLookup{customers: map[uint64]*models.Customer{1: {ID: 1}}}
	r := newScopedServer(store, lookup)

	w := perform(r, http.MethodGet, "/subscriptions", "5", string(models.RoleStaff))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, uint64(0), store.scopedCustomerID)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.Contains(t, w.Body.String(), `"customer_id":2`)
}
