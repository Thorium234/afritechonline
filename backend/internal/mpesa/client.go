package mpesa

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Thorium234/afritechonline/backend/internal/payments"
)

// ErrCredentialsNotConfigured is returned when the consumer key or secret is empty.
var ErrCredentialsNotConfigured = errors.New("mpesa credentials not configured")

// Config holds M-Pesa API credentials.
type Config struct {
	ConsumerKey    string
	ConsumerSecret string
	Shortcode      string
	Passkey        string
	Environment    string // "sandbox" or "production"
	CallbackURL    string
}

// Client handles M-Pesa API operations.
type Client struct {
	mu           sync.Mutex
	config       *Config
	httpClient   *http.Client
	accessToken  string
	tokenExpires time.Time
}

// NewClient creates a new M-Pesa API client.
func NewClient(config *Config) *Client {
	return &Client{
		config:     config,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Credentials returns the values the client uses now.
func (c *Client) Credentials() (key, secret, shortcode, passkey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.config.ConsumerKey, c.config.ConsumerSecret, c.config.Shortcode, c.config.Passkey
}

// SetCredentials updates the credentials and clears the cached token.
func (c *Client) SetCredentials(consumerKey, consumerSecret, shortcode, passkey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.config.ConsumerKey = consumerKey
	c.config.ConsumerSecret = consumerSecret
	c.config.Shortcode = shortcode
	c.config.Passkey = passkey
	c.accessToken = ""
	c.tokenExpires = time.Time{}
}

// CredentialState reports which credential values are set.
type CredentialState struct {
	ConsumerKey    bool `json:"consumer_key"`
	ConsumerSecret bool `json:"consumer_secret"`
	Shortcode      bool `json:"shortcode"`
	Passkey        bool `json:"passkey"`
}

// CredentialState reports which of the four credential values are present.
func (c *Client) CredentialState() CredentialState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return CredentialState{
		ConsumerKey:    c.config.ConsumerKey != "",
		ConsumerSecret: c.config.ConsumerSecret != "",
		Shortcode:      c.config.Shortcode != "",
		Passkey:        c.config.Passkey != "",
	}
}

// Authenticate fetches a new token with the current credentials, so a test
// uses the values in config and not a cached token.
func (c *Client) Authenticate(ctx context.Context) error {
	c.mu.Lock()
	c.accessToken = ""
	c.tokenExpires = time.Time{}
	c.mu.Unlock()
	_, err := c.getAccessToken(ctx)
	return err
}

// Configured reports whether all values needed for a STK push are set.
func (c *Client) Configured() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.config.ConsumerKey != "" && c.config.ConsumerSecret != "" &&
		c.config.Shortcode != "" && c.config.Passkey != ""
}

// Environment returns the gateway environment, "sandbox" or "production".
func (c *Client) Environment() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.config.Environment == "" {
		return "sandbox"
	}
	return c.config.Environment
}

// STKPushRequest represents an M-Pesa STK Push request.
type STKPushRequest struct {
	Amount           float64 `json:"amount"`
	PhoneNumber      string  `json:"phone_number"`
	AccountReference string  `json:"account_reference"`
	TransactionDesc  string  `json:"transaction_desc"`
}

// STKPushResponse represents an M-Pesa STK Push response.
type STKPushResponse struct {
	MerchantRequestID   string `json:"merchant_request_id"`
	CheckoutRequestID   string `json:"checkout_request_id"`
	ResponseCode        string `json:"response_code"`
	ResponseDescription string `json:"response_description"`
	CustomerMessage     string `json:"customer_message"`
}

// InitiateSTKPush starts an M-Pesa STK Push payment.
func (c *Client) InitiateSTKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error) {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	password, timestamp := generateSTKPassword(c.config.Shortcode, c.config.Passkey)

	payload := map[string]interface{}{
		"BusinessShortCode": c.config.Shortcode,
		"Password":          password,
		"Timestamp":         timestamp,
		"TransactionType":   "CustomerPayBillOnline",
		"Amount":            req.Amount,
		"PartyA":            req.PhoneNumber,
		"PartyB":            c.config.Shortcode,
		"PhoneNumber":       req.PhoneNumber,
		"CallBackURL":       c.config.CallbackURL,
		"AccountReference":  req.AccountReference,
		"TransactionDesc":   req.TransactionDesc,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://%s/mpesa/stkpush/v1/processrequest", c.getBaseURL())
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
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
	var stkResp STKPushResponse
	if err := json.Unmarshal(respBody, &stkResp); err != nil {
		return nil, err
	}

	return &stkResp, nil
}

// ValidateCallback validates the M-Pesa callback signature.
func (c *Client) ValidateCallback(body []byte, signature string) bool {
	h := hmac.New(md5.New, []byte(c.config.ConsumerSecret))
	h.Write(body)
	expected := hex.EncodeToString(h.Sum(nil))
	return hmac.Equal([]byte(signature), []byte(expected))
}

// CallbackResult holds the payment details from an M-Pesa callback.
type CallbackResult struct {
	Reference        string
	Status           string
	Amount           float64
	AccountReference string
}

// ParseCallback extracts payment details from a callback payload.
// Safaricom sends CamelCase keys; some gateways send snake_case, so key
// lookup ignores case and separators.
func (c *Client) ParseCallback(body []byte) (*CallbackResult, error) {
	var root map[string]interface{}
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}

	stk := childMap(childMap(root, "body"), "stkCallback")
	res := &CallbackResult{
		Reference: stringField(stk, "checkout_request_id"),
		Status:    payments.StatusCompleted,
	}
	if res.Reference == "" {
		res.Reference = stringField(stk, "merchant_request_id")
	}
	if code, ok := numberField(stk, "result_code"); !ok || code != 0 {
		res.Status = payments.StatusFailed
	}

	items, _ := childValue(childMap(stk, "callback_metadata"), "item").([]interface{})
	for _, raw := range items {
		item, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		switch normalizeKey(stringField(item, "name")) {
		case "amount":
			res.Amount, _ = numberField(item, "value")
		case "accountreference", "invoicereference":
			res.AccountReference = fmt.Sprintf("%v", childValue(item, "value"))
		}
	}

	return res, nil
}

// normalizeKey lowercases a key and drops underscores, dashes and spaces.
func normalizeKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(key)
}

// childMap finds a nested object by key, ignoring case and separators.
func childMap(m map[string]interface{}, key string) map[string]interface{} {
	v := childValue(m, key)
	out, _ := v.(map[string]interface{})
	if out == nil {
		return map[string]interface{}{}
	}
	return out
}

// childValue finds a value by key, ignoring case and separators.
func childValue(m map[string]interface{}, key string) interface{} {
	want := normalizeKey(key)
	for k, v := range m {
		if normalizeKey(k) == want {
			return v
		}
	}
	return nil
}

// stringField reads a string value from a map.
func stringField(m map[string]interface{}, key string) string {
	s, _ := childValue(m, key).(string)
	return s
}

// numberField reads a numeric value that may be a number or a string.
func numberField(m map[string]interface{}, key string) (float64, bool) {
	return numberValue(childValue(m, key))
}

func numberValue(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		f, err := strconv.ParseFloat(fmt.Sprintf("%v", v), 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
}

func (c *Client) getAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Before(c.tokenExpires) {
		return c.accessToken, nil
	}

	key, secret := c.config.ConsumerKey, c.config.ConsumerSecret
	if key == "" || secret == "" {
		return "", ErrCredentialsNotConfigured
	}

	url := fmt.Sprintf("%s/oauth/v1/generate?grant_type=client_credentials", c.getBaseURL())

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(key, secret)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", err
	}

	c.accessToken = tokenResp.AccessToken
	c.tokenExpires = time.Now().Add(time.Duration(tokenResp.ExpiresIn-60) * time.Second)
	return c.accessToken, nil
}

func (c *Client) getBaseURL() string {
	if c.config.Environment == "production" {
		return "https://api.safaricom.co.ke"
	}
	return "https://sandbox.safaricom.co.ke"
}

func generateSTKPassword(shortcode, passkey string) (string, string) {
	timestamp := time.Now().Format("20060102150405")
	data := shortcode + passkey + timestamp
	hash := sha256.Sum256([]byte(data))
	return base64.StdEncoding.EncodeToString(hash[:]), timestamp
}
