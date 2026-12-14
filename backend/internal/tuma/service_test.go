package tuma

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCredsStore struct {
	saved *Credentials
}

func (f *fakeCredsStore) Get(ctx context.Context) (*Credentials, error) {
	if f.saved == nil {
		return nil, sql.ErrNoRows
	}
	return f.saved, nil
}

func (f *fakeCredsStore) Save(ctx context.Context, email, apiKey string) error {
	f.saved = &Credentials{BusinessEmail: email, APIKey: apiKey}
	return nil
}

// roundTripperFunc is a test transport that answers without a network call.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoadCredentialsKeepsCachedTokenWhenValuesMatch(t *testing.T) {
	client := NewClient(&Config{})
	fetches := 0
	client.httpClient = &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		fetches++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"success":true,"token":"token-1","expires_in":3599}`)),
		}, nil
	})}
	store := &fakeCredsStore{saved: &Credentials{BusinessEmail: "shop@example.com", APIKey: "key"}}
	svc := NewService(client, store, newFakePaymentRepo(), &fakeInvoiceRepo{}, &fakeSubRepo{}, "http://callback")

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
	store.saved = &Credentials{BusinessEmail: "shop@example.com", APIKey: "key-2"}
	require.NoError(t, svc.loadCredentials(context.Background()))
	_, err = client.getAccessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, fetches)
}
