package callbackauth

import (
	"crypto/subtle"
	"net/http"
)

// HeaderName is the header a provider may use to send the shared secret.
const HeaderName = "X-Callback-Secret"

// Verify checks the shared secret on a callback request.
// It accepts the secret from the header or from the "secret" query parameter,
// because callback URLs registered with a provider cannot always set headers.
func Verify(r *http.Request, expected string) bool {
	if expected == "" {
		return false
	}
	provided := r.Header.Get(HeaderName)
	if provided == "" {
		provided = r.URL.Query().Get("secret")
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}
