package mikrotik

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

// Store is the part of the router repository the service needs.
type Store interface {
	Create(ctx context.Context, router *models.Router) (*models.Router, error)
	GetByID(ctx context.Context, id uint64) (*models.Router, error)
	List(ctx context.Context) ([]*models.Router, error)
	Update(ctx context.Context, router *models.Router) (*models.Router, error)
	Delete(ctx context.Context, id uint64) error
	UpdateStatus(ctx context.Context, id uint64, status string) error
	GetByToken(ctx context.Context, token string) (*models.Router, error)
	MarkOnboarded(ctx context.Context, id uint64, name, host string) error
}

// Service orchestrates router operations.
type Service struct {
	repo      Store
	sshClient *Client
}

// NewService creates a MikroTik service.
func NewService(repo Store, sshClient *Client) *Service {
	return &Service{repo: repo, sshClient: sshClient}
}

// Onboard creates a router record that is waiting for the generated script
// to run on the MikroTik device. It returns the record and the script text.
func (s *Service) Onboard(ctx context.Context, name, location, baseURL string) (*models.Router, string, error) {
	token, err := newOnboardToken()
	if err != nil {
		return nil, "", err
	}
	router := &models.Router{
		Name:         name,
		Location:     location,
		Status:       models.RouterStatusUnknown,
		OnboardToken: token,
	}
	created, err := s.repo.Create(ctx, router)
	if err != nil {
		return nil, "", err
	}
	return created, BuildOnboardScript(baseURL, token), nil
}

// CompleteOnboarding links a router after the onboarding script calls back.
func (s *Service) CompleteOnboarding(ctx context.Context, token, name, host, version string) (*models.Router, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("onboarding token is required")
	}
	router, err := s.repo.GetByToken(ctx, token)
	if err != nil {
		return nil, ErrNotFound
	}
	if strings.TrimSpace(host) == "" {
		return nil, errors.New("host is required")
	}
	if strings.TrimSpace(name) == "" {
		name = router.Name
	}
	if err := s.repo.MarkOnboarded(ctx, router.ID, name, host); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, router.ID)
}

// BuildOnboardScript returns a RouterOS script the admin pastes into the
// MikroTik terminal. The script reports the device identity and public address
// back to the dashboard and links the router automatically.
func BuildOnboardScript(baseURL, token string) string {
	url := strings.TrimRight(baseURL, "/") + "/api/v1/routers/register/" + token
	return fmt.Sprintf(`# Afritech Online router onboarding
# Paste this whole block into the MikroTik terminal (Winbox or SSH).
# The router reports its public address and links itself.
:local address ""
:do { :set address [/ip cloud get public-address] } on-error={ :set address "" }
:if ([:len $address] = 0 || $address = "0.0.0.0") do={
  :do { /ip cloud force-update } on-error={ :put "" }
  :delay 3s
  :do { :set address [/ip cloud get public-address] } on-error={ :set address "" }
}
:if ([:len $address] = 0 || $address = "0.0.0.0") do={
  :foreach i in=[/ip address find] do={
    :local a [/ip address get $i address]
    :local ip [:pick $a 0 [:find $a "/"]]
    :if ($ip != "0.0.0.0") do={ :set address $ip }
  }
}
/tool fetch url="%s?host=$address" keep-result=no
:put "Afritech Online: router linked"`, url)
}

func newOnboardToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Register adds a new router to the database.
func (s *Service) Register(ctx context.Context, router *models.Router) (*models.Router, error) {
	if router.Status == "" {
		router.Status = models.RouterStatusUnknown
	}
	router.APIPort = defaultAPIPort(router.APIPort)
	return s.repo.Create(ctx, router)
}

// Get returns a router by ID.
func (s *Service) Get(ctx context.Context, id uint64) (*models.Router, error) {
	router, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return router, nil
}

// List returns all routers.
func (s *Service) List(ctx context.Context) ([]*models.Router, error) {
	return s.repo.List(ctx)
}

// Update modifies a router.
func (s *Service) Update(ctx context.Context, router *models.Router) (*models.Router, error) {
	return s.repo.Update(ctx, router)
}

// Delete removes a router.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	return s.repo.Delete(ctx, id)
}

// TestConnection verifies connectivity to the router.
func (s *Service) TestConnection(ctx context.Context, router *models.Router) (string, string, error) {
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	identity, version, err := client.TestConnection(ctx)
	if err != nil {
		_ = s.repo.UpdateStatus(ctx, router.ID, models.RouterStatusOffline)
		return "", "", err
	}
	_ = s.repo.UpdateStatus(ctx, router.ID, models.RouterStatusOnline)
	return identity, version, nil
}

// ProvisionUser creates a network user on the router.
func (s *Service) ProvisionUser(ctx context.Context, routerID uint64, username, password, profile string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	userService := NewUserService(client)
	return userService.CreateUser(ctx, username, password, profile)
}

// RemoveUser deletes a network user from the router.
func (s *Service) RemoveUser(ctx context.Context, routerID uint64, username string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	userService := NewUserService(client)
	return userService.DeleteUser(ctx, username)
}

// EnableUser enables a network user on the router.
func (s *Service) EnableUser(ctx context.Context, routerID uint64, username string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	userService := NewUserService(client)
	return userService.EnableUser(ctx, username)
}

// DisableUser disables a network user on the router.
func (s *Service) DisableUser(ctx context.Context, routerID uint64, username string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	userService := NewUserService(client)
	return userService.DisableUser(ctx, username)
}

// CreateProfile creates a bandwidth profile on the router.
func (s *Service) CreateProfile(ctx context.Context, routerID uint64, name, rateLimit string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	profileService := NewProfileService(client)
	return profileService.CreateProfile(ctx, name, rateLimit)
}

// ActiveSessions returns active sessions on the router.
func (s *Service) ActiveSessions(ctx context.Context, routerID uint64) ([]string, error) {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return nil, err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	sessionService := NewSessionService(client)
	return sessionService.ActiveSessions(ctx)
}

// DisconnectSession terminates an active session on the router.
func (s *Service) DisconnectSession(ctx context.Context, routerID uint64, username string) error {
	router, err := s.repo.GetByID(ctx, routerID)
	if err != nil {
		return err
	}
	client := NewClient(router.Host, router.Username, router.PasswordEnc, 5*time.Second)
	sessionService := NewSessionService(client)
	return sessionService.DisconnectSession(ctx, username)
}

func defaultAPIPort(port int) int {
	if port <= 0 {
		return 8728
	}
	return port
}
