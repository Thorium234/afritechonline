package tuma

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Thorium234/afritechonline/backend/pkg/callbackauth"
	"github.com/Thorium234/afritechonline/backend/pkg/paymentmatch"
	"github.com/Thorium234/afritechonline/backend/pkg/response"
)

// Handler exposes Tuma HTTP endpoints.
type Handler struct {
	service        *Service
	callbackSecret string
}

// NewHandler creates a Tuma handler.
func NewHandler(service *Service, callbackSecret string) *Handler {
	return &Handler{service: service, callbackSecret: callbackSecret}
}

type credentialsRequest struct {
	BusinessEmail string `json:"business_email" binding:"required"`
	APIKey        string `json:"api_key" binding:"required"`
}

type stkPushRequest struct {
	InvoiceID   uint64  `json:"invoice_id"`
	PhoneNumber string  `json:"phone_number"`
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
}

// GetCredentials returns stored (masked) credentials.
func (h *Handler) GetCredentials(c *gin.Context) {
	creds, err := h.service.Credentials(c.Request.Context())
	if err != nil {
		// No credentials stored yet.
		response.JSON(c, http.StatusOK, gin.H{"configured": false})
		return
	}
	response.JSON(c, http.StatusOK, gin.H{
		"configured":     true,
		"business_email": creds.BusinessEmail,
		"api_key":        creds.APIKey,
	})
}

// SaveCredentials stores credentials entered once.
func (h *Handler) SaveCredentials(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.service.Configure(c.Request.Context(), req.BusinessEmail, req.APIKey); err != nil {
		response.Err(c, http.StatusInternalServerError, err)
		return
	}
	response.JSON(c, http.StatusOK, gin.H{"message": "credentials saved"})
}

// TestConnection verifies credentials.
func (h *Handler) TestConnection(c *gin.Context) {
	if err := h.service.TestConnection(c.Request.Context()); err != nil {
		response.Err(c, http.StatusBadRequest, err)
		return
	}
	response.JSON(c, http.StatusOK, gin.H{"message": "connection successful"})
}

// STKPush initiates a Tuma STK Push request.
func (h *Handler) STKPush(c *gin.Context) {
	var req stkPushRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.InvoiceID == 0 {
		response.Validation(c, map[string]string{"invoice_id": "invoice_id is required"})
		return
	}
	if req.PhoneNumber == "" {
		response.Validation(c, map[string]string{"phone_number": "phone_number is required"})
		return
	}
	if req.Amount <= 0 {
		response.Validation(c, map[string]string{"amount": "amount must be positive"})
		return
	}

	resp, err := h.service.STKPush(c.Request.Context(), req.InvoiceID, req.PhoneNumber, req.Amount, req.Description)
	if err != nil {
		response.Err(c, http.StatusInternalServerError, err)
		return
	}
	response.JSON(c, http.StatusOK, gin.H{"data": resp})
}

// Callback handles Tuma payment callbacks.
func (h *Handler) Callback(c *gin.Context) {
	if h.callbackSecret == "" {
		response.Error(c, http.StatusServiceUnavailable, "callback verification is not configured")
		return
	}
	if !callbackauth.Verify(c.Request, h.callbackSecret) {
		response.Error(c, http.StatusUnauthorized, "invalid callback secret")
		return
	}

	body, err := c.GetRawData()
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid body")
		return
	}
	if err := h.service.ProcessCallback(c.Request.Context(), body); err != nil {
		if paymentmatch.IsMismatch(err) {
			response.Err(c, http.StatusBadRequest, err)
			return
		}
		response.Err(c, http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusOK)
}
