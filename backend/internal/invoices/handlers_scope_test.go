package invoices

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

func scopedContext(method, target string, customerID uint64, params gin.Params) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, nil)
	c.Set("customerID", customerID)
	c.Params = params
	return c, w
}

// A customer asking for another customer's list must get their own rows.
func TestCustomerInvoiceListIsScoped(t *testing.T) {
	repo := new(MockInvoiceRepo)
	svc := NewService(repo, new(MockSubscriptionProvider))
	h := NewHandler(svc)

	repo.On("List", mock.Anything, uint64(1), "", 20, 0).
		Return([]*models.Invoice{{ID: 10, CustomerID: 1}}, int64(1), nil)

	c, w := scopedContext(http.MethodGet, "/invoices?customer_id=2", 1, nil)
	h.List(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"customer_id":1`)
	assert.NotContains(t, w.Body.String(), `"customer_id":2`)
	repo.AssertExpectations(t)
}

// A customer asking for another customer's invoice must get 404.
func TestCustomerCannotReadAnotherInvoice(t *testing.T) {
	repo := new(MockInvoiceRepo)
	svc := NewService(repo, new(MockSubscriptionProvider))
	h := NewHandler(svc)

	repo.On("GetByID", mock.Anything, uint64(9)).
		Return(&models.Invoice{ID: 9, CustomerID: 2}, nil)

	c, w := scopedContext(http.MethodGet, "/invoices/9", 1, gin.Params{{Key: "id", Value: "9"}})
	h.Get(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
	repo.AssertExpectations(t)
}

// A customer can still read an invoice that belongs to them.
func TestCustomerCanReadOwnInvoice(t *testing.T) {
	repo := new(MockInvoiceRepo)
	svc := NewService(repo, new(MockSubscriptionProvider))
	h := NewHandler(svc)

	repo.On("GetByID", mock.Anything, uint64(9)).
		Return(&models.Invoice{ID: 9, CustomerID: 1}, nil)

	c, w := scopedContext(http.MethodGet, "/invoices/9", 1, gin.Params{{Key: "id", Value: "9"}})
	h.Get(c)

	assert.Equal(t, http.StatusOK, w.Code)
	repo.AssertExpectations(t)
}
