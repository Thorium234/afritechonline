package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

type fakeCustomerLookup struct {
	customer *models.Customer
	err      error
	called   bool
}

func (f *fakeCustomerLookup) GetByUserID(ctx context.Context, userID uint64) (*models.Customer, error) {
	f.called = true
	return f.customer, f.err
}

func runScope(role models.Role, userID uint64, lookup CustomerLookup) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", role)
		c.Set("userID", userID)
		c.Next()
	})
	r.Use(CustomerScope(lookup))
	r.GET("/x", func(c *gin.Context) {
		id, ok := c.Get("customerID")
		c.JSON(http.StatusOK, gin.H{"customer_id": id, "scoped": ok})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.ServeHTTP(w, req)
	return w
}

func TestCustomerScopeLinksLoginToCustomer(t *testing.T) {
	lookup := &fakeCustomerLookup{customer: &models.Customer{ID: 7}}
	w := runScope(models.RoleCustomer, 42, lookup)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"customer_id":7`)
	assert.True(t, lookup.called)
}

func TestCustomerScopeRejectsUnlinkedLogin(t *testing.T) {
	lookup := &fakeCustomerLookup{err: errors.New("not linked")}
	w := runScope(models.RoleCustomer, 42, lookup)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.True(t, lookup.called)
}

func TestCustomerScopeDoesNotRestrictStaff(t *testing.T) {
	lookup := &fakeCustomerLookup{customer: &models.Customer{ID: 7}}
	w := runScope(models.RoleStaff, 42, lookup)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"scoped":false`)
	assert.False(t, lookup.called)
}
