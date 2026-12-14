package mpesa

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Thorium234/afritechonline/backend/pkg/callbackauth"
	"github.com/Thorium234/afritechonline/backend/pkg/paymentmatch"
)

// Handler exposes M-Pesa HTTP endpoints.
type Handler struct {
	service        *Service
	callbackSecret string
}

// NewHandler creates an M-Pesa handler.
func NewHandler(service *Service, callbackSecret string) *Handler {
	return &Handler{service: service, callbackSecret: callbackSecret}
}

// Status reports whether M-Pesa is ready to send STK push requests.
func (h *Handler) Status(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": h.service.Status(c.Request.Context())})
}

type credentialsRequest struct {
	ConsumerKey    string `json:"consumer_key" binding:"required"`
	ConsumerSecret string `json:"consumer_secret" binding:"required"`
	Shortcode      string `json:"shortcode" binding:"required"`
	Passkey        string `json:"passkey" binding:"required"`
}

// SaveCredentials stores the M-Pesa credentials. They are used at once.
func (h *Handler) SaveCredentials(c *gin.Context) {
	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "invalid request body", "status": http.StatusBadRequest}})
		return
	}
	if err := h.service.Configure(c.Request.Context(), req.ConsumerKey, req.ConsumerSecret, req.Shortcode, req.Passkey); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"message": "credentials saved", "status": h.service.Status(c.Request.Context())}})
}

// TestConnection checks the current credentials without a server restart.
func (h *Handler) TestConnection(c *gin.Context) {
	if err := h.service.TestConnection(c.Request.Context()); err != nil {
		if errors.Is(err, ErrCredentialsNotConfigured) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": ErrCredentialsNotConfigured.Error(), "status": http.StatusServiceUnavailable}})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusBadRequest}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"message": "connection successful"}})
}

// STKPush initiates an STK Push request.
func (h *Handler) STKPush(c *gin.Context) {
	var req struct {
		InvoiceID   uint64  `json:"invoice_id"`
		PhoneNumber string  `json:"phone_number"`
		Amount      float64 `json:"amount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "invalid request body", "status": http.StatusBadRequest}})
		return
	}

	resp, err := h.service.STKPush(c.Request.Context(), req.InvoiceID, req.PhoneNumber, req.Amount)
	if err != nil {
		// Without a consumer key and secret no STK push can be sent.
		if errors.Is(err, ErrCredentialsNotConfigured) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": ErrCredentialsNotConfigured.Error(), "status": http.StatusServiceUnavailable}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// Callback handles M-Pesa payment callbacks.
func (h *Handler) Callback(c *gin.Context) {
	if h.callbackSecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": "callback verification is not configured", "status": http.StatusServiceUnavailable}})
		return
	}
	if !callbackauth.Verify(c.Request, h.callbackSecret) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"message": "invalid callback secret", "status": http.StatusUnauthorized}})
		return
	}

	body, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "invalid body", "status": http.StatusBadRequest}})
		return
	}

	if err := h.service.ProcessCallback(c.Request.Context(), body); err != nil {
		if paymentmatch.IsMismatch(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusBadRequest}})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusInternalServerError}})
		return
	}

	c.Status(http.StatusOK)
}
