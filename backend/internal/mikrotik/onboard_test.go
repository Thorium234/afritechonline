package mikrotik

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

func TestBuildOnboardScriptUsesSimpleGetFetch(t *testing.T) {
	script := BuildOnboardScript("https://panel.example.com/", "token123")

	// RouterOS v6 and v7 both support this plain GET fetch.
	assert.Contains(t, script, "https://panel.example.com/api/v1/routers/register/token123?host=$address")
	assert.Contains(t, script, "keep-result=no")
	// No JSON body, POST flag, or custom headers that older RouterOS rejects.
	assert.NotContains(t, script, "http-data")
	assert.NotContains(t, script, "http-method")
	assert.NotContains(t, script, "http-header-field")
	// Public address, with fallbacks when cloud is disabled or not ready.
	assert.Contains(t, script, "/ip cloud get public-address")
	assert.Contains(t, script, "/ip cloud force-update")
	assert.Contains(t, script, "/ip address find")
}

func TestBuildOnboardScriptFallsBackOnEmptyOrZeroAddress(t *testing.T) {
	script := BuildOnboardScript("https://panel.example.com", "tok")

	// Both checks must reject an empty address and 0.0.0.0.
	assert.Equal(t, 2, strings.Count(script, "[:len $address] = 0 || $address = "))
	// The interface fallback must also skip 0.0.0.0.
	assert.Contains(t, script, ":if ($ip != ")
	assert.Equal(t, 3, strings.Count(script, "0.0.0.0"))
}

func TestOnboardCreatesPendingRouterWithToken(t *testing.T) {
	repo := new(MockRouterRepo)
	svc := NewService(repo, nil)

	repo.On("Create", mock.Anything, mock.MatchedBy(func(r *models.Router) bool {
		return r.Name == "edge" && r.Location == "Kona" &&
			r.Status == models.RouterStatusUnknown && len(r.OnboardToken) == 48
	})).Return(&models.Router{ID: 1, Name: "edge"}, nil)

	_, script, err := svc.Onboard(context.Background(), "edge", "Kona", "https://panel.example.com")
	assert.NoError(t, err)
	assert.Contains(t, script, "/api/v1/routers/register/")
	repo.AssertExpectations(t)
}

func TestCompleteOnboardingRejectsUnknownToken(t *testing.T) {
	repo := new(MockRouterRepo)
	svc := NewService(repo, nil)

	repo.On("GetByToken", mock.Anything, "missing").Return(nil, ErrNotFound)

	_, err := svc.CompleteOnboarding(context.Background(), "missing", "edge", "41.0.0.1", "7.15")
	assert.ErrorIs(t, err, ErrNotFound)
	repo.AssertExpectations(t)
}

func TestCompleteOnboardingLinksRouter(t *testing.T) {
	repo := new(MockRouterRepo)
	svc := NewService(repo, nil)

	repo.On("GetByToken", mock.Anything, "tok").Return(&models.Router{ID: 1, Name: "edge"}, nil)
	repo.On("MarkOnboarded", mock.Anything, uint64(1), "edge", "41.0.0.1").Return(nil)
	repo.On("GetByID", mock.Anything, uint64(1)).Return(&models.Router{
		ID: 1, Name: "edge", Host: "41.0.0.1", Status: models.RouterStatusOnline,
	}, nil)

	got, err := svc.CompleteOnboarding(context.Background(), "tok", "edge", "41.0.0.1", "7.15")
	assert.NoError(t, err)
	assert.Equal(t, models.RouterStatusOnline, got.Status)
	repo.AssertExpectations(t)
}

// The generated script uses a GET call, so the handler must accept it.
func TestRegisterHandlerAcceptsGetCallback(t *testing.T) {
	repo := new(MockRouterRepo)
	svc := NewService(repo, nil)
	h := NewHandler(svc, "https://panel.example.com")

	repo.On("GetByToken", mock.Anything, "tok").Return(&models.Router{ID: 1, Name: "edge"}, nil)
	repo.On("MarkOnboarded", mock.Anything, uint64(1), "edge", "41.0.0.1").Return(nil)
	repo.On("GetByID", mock.Anything, uint64(1)).Return(&models.Router{
		ID: 1, Name: "edge", Host: "41.0.0.1", Status: models.RouterStatusOnline,
	}, nil)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/routers/register/tok?host=41.0.0.1", nil)
	c.Params = gin.Params{{Key: "token", Value: "tok"}}

	h.Register(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"ONLINE"`)
	repo.AssertExpectations(t)
}
