package mpesa

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetAccessTokenFailsWithoutCredentials(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
	}{
		{name: "both empty", cfg: &Config{}},
		{name: "key only", cfg: &Config{ConsumerKey: "key"}},
		{name: "secret only", cfg: &Config{ConsumerSecret: "secret"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := NewClient(tc.cfg)

			token, err := client.getAccessToken(context.Background())

			assert.Empty(t, token)
			assert.ErrorIs(t, err, ErrCredentialsNotConfigured)
			assert.Equal(t, "mpesa credentials not configured", err.Error())
		})
	}
}

func TestGetAccessTokenAfterSetCredentialsKeepsConfiguredCheck(t *testing.T) {
	client := NewClient(&Config{ConsumerKey: "key", ConsumerSecret: "secret"})
	client.SetCredentials("", "", "", "")

	_, err := client.getAccessToken(context.Background())

	assert.True(t, errors.Is(err, ErrCredentialsNotConfigured))
}
