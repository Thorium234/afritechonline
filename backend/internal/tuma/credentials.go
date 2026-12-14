package tuma

import (
	"context"
	"database/sql"
	"time"
)

// Credentials holds stored Tuma gateway credentials.
type Credentials struct {
	ID            uint64    `json:"id"`
	BusinessEmail string    `json:"business_email"`
	APIKey        string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CredentialsStore persists Tuma credentials.
type CredentialsStore interface {
	Get(ctx context.Context) (*Credentials, error)
	Save(ctx context.Context, email, apiKey string) error
}

// CredentialsRepository implements CredentialsStore using MySQL.
type CredentialsRepository struct {
	db *sql.DB
}

// NewCredentialsRepository creates a repository.
func NewCredentialsRepository(db *sql.DB) *CredentialsRepository {
	return &CredentialsRepository{db: db}
}

// Get returns the stored credentials, or sql.ErrNoRows if none.
func (r *CredentialsRepository) Get(ctx context.Context) (*Credentials, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, business_email, api_key, created_at, updated_at
		 FROM tuma_credentials ORDER BY id ASC LIMIT 1`)
	var c Credentials
	if err := row.Scan(&c.ID, &c.BusinessEmail, &c.APIKey, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save upserts the single stored credential row.
func (r *CredentialsRepository) Save(ctx context.Context, email, apiKey string) error {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tuma_credentials`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		_, err := r.db.ExecContext(ctx,
			`INSERT INTO tuma_credentials (business_email, api_key) VALUES (?, ?)`,
			email, apiKey)
		return err
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE tuma_credentials SET business_email = ?, api_key = ?`,
		email, apiKey)
	return err
}