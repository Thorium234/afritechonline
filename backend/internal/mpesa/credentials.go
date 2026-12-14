package mpesa

import (
	"context"
	"database/sql"
	"time"
)

// StoredCredentials holds saved M-Pesa gateway credentials.
type StoredCredentials struct {
	ID             uint64    `json:"id"`
	ConsumerKey    string    `json:"-"`
	ConsumerSecret string    `json:"-"`
	Shortcode      string    `json:"shortcode"`
	Passkey        string    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// CredentialsStore persists M-Pesa credentials.
type CredentialsStore interface {
	Get(ctx context.Context) (*StoredCredentials, error)
	Save(ctx context.Context, key, secret, shortcode, passkey string) error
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
func (r *CredentialsRepository) Get(ctx context.Context) (*StoredCredentials, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, consumer_key, consumer_secret, shortcode, passkey, created_at, updated_at
		 FROM mpesa_credentials ORDER BY id ASC LIMIT 1`)
	var c StoredCredentials
	if err := row.Scan(&c.ID, &c.ConsumerKey, &c.ConsumerSecret, &c.Shortcode, &c.Passkey, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save upserts the single stored credential row.
func (r *CredentialsRepository) Save(ctx context.Context, key, secret, shortcode, passkey string) error {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mpesa_credentials`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		_, err := r.db.ExecContext(ctx,
			`INSERT INTO mpesa_credentials (consumer_key, consumer_secret, shortcode, passkey)
			 VALUES (?, ?, ?, ?)`,
			key, secret, shortcode, passkey)
		return err
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE mpesa_credentials SET consumer_key = ?, consumer_secret = ?, shortcode = ?, passkey = ?`,
		key, secret, shortcode, passkey)
	return err
}
