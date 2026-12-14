package radius

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/Thorium234/afritechonline/backend/internal/models"
)

// Service implements RADIUS business rules.
type Service struct {
	repo *Repository
}

// NewService creates a radius service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// CreateUser adds a new RADIUS user.
func (s *Service) CreateUser(ctx context.Context, u *models.RadiusUser) (*models.RadiusUser, error) {
	return s.repo.Create(ctx, u)
}

// ListUsers returns all RADIUS users.
func (s *Service) ListUsers(ctx context.Context) ([]*models.RadiusUser, error) {
	return s.repo.List(ctx)
}

// GetUser retrieves a RADIUS user.
func (s *Service) GetUser(ctx context.Context, username string) (*models.RadiusUser, error) {
	user, err := s.repo.GetByUsername(ctx, username)
	if err != nil {
		return nil, ErrNotFound
	}
	return user, nil
}

// UpdateUser modifies a RADIUS user.
// Empty fields in u keep their stored value. This stops a partial update from
// clearing the password or the speed of an existing user.
func (s *Service) UpdateUser(ctx context.Context, u *models.RadiusUser) (*models.RadiusUser, error) {
	existing, err := s.repo.GetByUsername(ctx, u.Username)
	if err != nil {
		return nil, ErrNotFound
	}
	if u.Password != "" {
		existing.Password = u.Password
	}
	if u.Profile != "" {
		existing.Profile = u.Profile
	}
	if u.Speed != "" {
		existing.Speed = u.Speed
	}
	if u.ExpiryDate != nil {
		existing.ExpiryDate = u.ExpiryDate
	}
	return s.repo.Update(ctx, existing)
}

// DeleteUser removes a RADIUS user.
func (s *Service) DeleteUser(ctx context.Context, username string) error {
	return s.repo.Delete(ctx, username)
}

// RefreshExpired disables expired users.
func (s *Service) RefreshExpired(ctx context.Context) (int64, error) {
	usernames, err := s.repo.ListExpired(ctx)
	if err != nil {
		return 0, err
	}
	for _, username := range usernames {
		u, err := s.repo.GetByUsername(ctx, username)
		if err != nil {
			continue
		}
		u.Profile = "disabled"
		_, _ = s.repo.Update(ctx, u)
	}
	return int64(len(usernames)), nil
}

// ProvisionFromSubscription creates or refreshes a RADIUS user from a
// subscription. The username is derived from the customer so that a
// re-provision updates the existing account instead of making a new one.
func (s *Service) ProvisionFromSubscription(ctx context.Context, sub *models.Subscription, pkg *models.InternetPackage) (*models.RadiusUser, error) {
	username := fmt.Sprintf("cust-%d", sub.CustomerID)
	speed := fmt.Sprintf("%dM/%dM", pkg.DownloadMbps, pkg.UploadMbps)

	if existing, err := s.repo.GetByUsername(ctx, username); err == nil && existing != nil {
		if err := s.repo.Delete(ctx, username); err != nil {
			return nil, err
		}
	}

	password, err := randomPassword()
	if err != nil {
		return nil, err
	}

	user := &models.RadiusUser{
		Username:   username,
		Password:   password,
		Profile:    pkg.Name,
		Speed:      speed,
		ExpiryDate: &sub.ExpiryDate,
	}
	return s.repo.Create(ctx, user)
}

// randomPassword returns a 24 character hex string for a new RADIUS account.
func randomPassword() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
