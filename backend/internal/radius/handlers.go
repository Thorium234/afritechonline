package radius

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

// Handler exposes radius HTTP endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates a radius handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// List returns RADIUS users.
func (h *Handler) List(c *gin.Context) {
	users, err := h.service.ListUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": "failed to list users", "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"users": users, "total": len(users)}})
}

// Get returns a single RADIUS user.
func (h *Handler) Get(c *gin.Context) {
	username := c.Param("username")
	user, err := h.service.GetUser(c.Request.Context(), username)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"message": "user not found", "status": http.StatusNotFound}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user": user}})
}

// Create adds a new RADIUS user.
func (h *Handler) Create(c *gin.Context) {
	var req struct {
		Username   string     `json:"username"`
		Password   string     `json:"password"`
		Profile    string     `json:"profile"`
		Speed      string     `json:"speed"`
		ExpiryDate *time.Time `json:"expiry_date"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "invalid request body", "status": http.StatusBadRequest}})
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "username and password are required", "status": http.StatusBadRequest}})
		return
	}

	if _, err := h.service.GetUser(c.Request.Context(), req.Username); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"message": "user already exists", "status": http.StatusConflict}})
		return
	}

	if req.Profile == "" {
		req.Profile = "default"
	}

	user := &models.RadiusUser{
		Username:   req.Username,
		Password:   req.Password,
		Profile:    req.Profile,
		Speed:      req.Speed,
		ExpiryDate: req.ExpiryDate,
	}
	created, err := h.service.CreateUser(c.Request.Context(), user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": "failed to create user", "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"user": created}})
}

// Update modifies a RADIUS user.
func (h *Handler) Update(c *gin.Context) {
	username := c.Param("username")
	var req struct {
		Password string `json:"password"`
		Profile  string `json:"profile"`
		Speed    string `json:"speed"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "invalid request body", "status": http.StatusBadRequest}})
		return
	}
	user := &models.RadiusUser{
		Username: username,
		Password: req.Password,
		Profile:  req.Profile,
		Speed:    req.Speed,
	}
	updated, err := h.service.UpdateUser(c.Request.Context(), user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"user": updated}})
}

// Delete removes a RADIUS user.
func (h *Handler) Delete(c *gin.Context) {
	username := c.Param("username")
	if err := h.service.DeleteUser(c.Request.Context(), username); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"message": err.Error(), "status": http.StatusInternalServerError}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"message": "user deleted"}})
}
