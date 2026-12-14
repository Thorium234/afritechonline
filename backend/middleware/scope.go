package middleware

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/pkg/response"
)

// CustomerLookup resolves the customer record linked to a user login.
type CustomerLookup interface {
	GetByUserID(ctx context.Context, userID uint64) (*models.Customer, error)
}

// CustomerScope limits customer logins to their own data.
// Staff roles pass through unchanged. For a CUSTOMER it stores the matching
// customer ID on the request so handlers can filter and check ownership.
func CustomerScope(lookup CustomerLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, ok := c.Get("role")
		if !ok || role.(models.Role) != models.RoleCustomer {
			c.Next()
			return
		}
		raw, ok := c.Get("userID")
		if !ok {
			response.Error(c, http.StatusForbidden, "customer account is not linked")
			c.Abort()
			return
		}
		userID, ok := raw.(uint64)
		if !ok {
			response.Error(c, http.StatusForbidden, "customer account is not linked")
			c.Abort()
			return
		}
		customer, err := lookup.GetByUserID(c.Request.Context(), userID)
		if err != nil {
			response.Error(c, http.StatusForbidden, "customer account is not linked")
			c.Abort()
			return
		}
		c.Set("customerID", customer.ID)
		c.Next()
	}
}
