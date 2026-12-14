package tuma

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Config holds Tuma API credentials.
type Config struct {
	BusinessEmail string
	APIKey        string
	BaseURL       string
	CallbackURL   string
}

// Client handles Tuma API operations.
type Client struct {
	mu           sync.Mutex
	config       *Config
	httpClient   *http.Client
	accessToken  string
	tokenExpires time.Time
}

// NewClient creates a new Tuma API client.
func NewClient(config *Config) *Client {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.tuma.co.ke"
	}
	return &Client{
		config:     config,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// SetCredentials updates the stored credentials and clears the cached token.
func (c *Client) SetCredentials(email, apiKey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.config.BusinessEmail = email
	c.config.APIKey = apiKey
	c.accessToken = ""
	c.tokenExpires = time.Time{}
}

// Credentials returns current credentials.
func (c *Client) Credentials() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.config.BusinessEmail, c.config.APIKey
}

// STKPushRequest represents a Tuma STK push request.
type STKPushRequest struct {
	Amount      float64 `json:"amount"`
	Phone       string  `json:"phone"`
	CallbackURL string  `json:"callback_url"`
	Description string  `json:"description"`
}

// STKPushResponse represents a Tuma STK push response.
type STKPushResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		MerchantRequestID string `json:"merchant_request_id"`
		CheckoutRequestID string `json:"checkout_request_id"`
		CustomerMessage   string `json:"customer_message"`
	} `json:"data"`
}

// CallbackPayload represents a Tuma callback payload.
type CallbackPayload struct {
	Type               string  `json:"type"`
	Status             string  `json:"status"`
	MerchantRequestID  string  `json:"merchant_request_id"`
	CheckoutRequestID  string  `json:"checkout_request_id"`
	ResultCode         int     `json:"result_code"`
	ResultDesc         string  `json:"result_desc"`
	Timestamp          string  `json:"timestamp"`
	MpesaReceiptNumber string  `json:"mpesa_receipt_number"`
	Amount             float64 `json:"amount"`
	FailureReason      string  `json:"failure_reason"`
	AccountReference   string  `json:"account_reference"`
	InvoiceReference   string  `json:"invoice_reference"`
}

// tokenResponse represents the Tuma auth token response.
type tokenResponse struct {
	Success   bool   `json:"success"`
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
	Message   string `json:"message"`
}

// authRequest represents the Tuma auth request.
type authRequest struct {
	Email  string `json:"email"`
	APIKey string `json:"api_key"`
}

// InitiateSTKPush starts a Tuma STK Push payment.
func (c *Client) InitiateSTKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error) {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	callbackURL := req.CallbackURL
	if callbackURL == "" {
		callbackURL = c.config.CallbackURL
	}

	payload := map[string]interface{}{
		"amount":       req.Amount,
		"phone":        req.Phone,
		"callback_url": callbackURL,
		"description":  req.Description,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	url := strings.TrimRight(c.config.BaseURL, "/") + "/payment/stk-push"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tuma stk push failed: %s", string(respBody))
	}

	var stkResp STKPushResponse
	if err := json.Unmarshal(respBody, &stkResp); err != nil {
		return nil, err
	}
	if !stkResp.Success {
		return nil, fmt.Errorf("tuma stk push failed: %s", stkResp.Message)
	}
	return &stkResp, nil
}

// Authenticate verifies credentials by requesting a token.
func (c *Client) Authenticate(ctx context.Context) error {
	_, err := c.getAccessToken(ctx)
	return err
}

// InvoiceReferenceString returns the invoice reference from whichever field is set.
func (p *CallbackPayload) InvoiceReferenceString() string {
	if p.InvoiceReference != "" {
		return p.InvoiceReference
	}
	return p.AccountReference
}

// ParseCallback extracts payment details from a callback payload.
func (c *Client) ParseCallback(body []byte) (*CallbackPayload, error) {
	var payload CallbackPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func (c *Client) getAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Before(c.tokenExpires) {
		return c.accessToken, nil
	}

	email, apiKey := c.config.BusinessEmail, c.config.APIKey
	if email == "" || apiKey == "" {
		return "", fmt.Errorf("tuma credentials not configured")
	}

	payload := authRequest{Email: email, APIKey: apiKey}
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(c.config.BaseURL, "/") + "/auth/token"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("tuma auth failed: %s", string(respBody))
	}

	var tr tokenResponse
	if err := json.Unmarshal(respBody, &tr); err != nil {
		return "", err
	}
	if !tr.Success || tr.Token == "" {
		return "", fmt.Errorf("tuma auth failed: %s", tr.Message)
	}

	c.accessToken = tr.Token
	if tr.ExpiresIn > 0 {
		c.tokenExpires = time.Now().Add(time.Duration(tr.ExpiresIn-60) * time.Second)
	} else {
		c.tokenExpires = time.Now().Add(23 * time.Hour)
	}
	return c.accessToken, nil
}
