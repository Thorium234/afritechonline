package mpesa

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadCredentialsKeepsCachedTokenWhenValuesMatch(t *testing.T) {
	client := NewClient(&Config{})
	fetches := 0
	client.httpClient = &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		fetches++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"access_token":"token-1","expires_in":3599}`)),
		}, nil
	})}
	store := &fakeCredsStore{saved: &StoredCredentials{
		ConsumerKey:    "key",
		ConsumerSecret: "secret",
		Shortcode:      "174379",
		Passkey:        "passkey",
	}}
	svc := NewService(client, store, newFakePaymentRepo(), &fakeInvoiceRepo{}, &fakeSubRepo{})

	require.NoError(t, svc.loadCredentials(context.Background()))
	_, err := client.getAccessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, fetches)

	// The same saved values must not clear the cached token.
	require.NoError(t, svc.loadCredentials(context.Background()))
	_, err = client.getAccessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, fetches)

	// New saved values must clear the cached token.
	store.saved = &StoredCredentials{
		ConsumerKey:    "key-2",
		ConsumerSecret: "secret-2",
		Shortcode:      "174379",
		Passkey:        "passkey",
	}
	require.NoError(t, svc.loadCredentials(context.Background()))
	_, err = client.getAccessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, fetches)
}

func TestLoadCredentialsWithoutSavedRowKeepsConfigValues(t *testing.T) {
	client := NewClient(&Config{ConsumerKey: "env-key", ConsumerSecret: "env-secret"})
	svc := NewService(client, &fakeCredsStore{}, newFakePaymentRepo(), &fakeInvoiceRepo{}, &fakeSubRepo{})

	require.NoError(t, svc.loadCredentials(context.Background()))

	key, secret, _, _ := client.Credentials()
	assert.Equal(t, "env-key", key)
	assert.Equal(t, "env-secret", secret)
}
