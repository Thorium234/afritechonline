package mpesa

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialsRepositoryGet(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, consumer_key, consumer_secret, shortcode, passkey, created_at, updated_at FROM mpesa_credentials ORDER BY id ASC LIMIT 1")).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "consumer_key", "consumer_secret", "shortcode", "passkey", "created_at", "updated_at",
		}).AddRow(1, "key", "secret", "174379", "passkey", now, now))

	c, err := NewCredentialsRepository(db).Get(context.Background())

	require.NoError(t, err)
	assert.Equal(t, uint64(1), c.ID)
	assert.Equal(t, "key", c.ConsumerKey)
	assert.Equal(t, "secret", c.ConsumerSecret)
	assert.Equal(t, "174379", c.Shortcode)
	assert.Equal(t, "passkey", c.Passkey)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestCredentialsRepositoryGetReturnsNoRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, consumer_key, consumer_secret, shortcode, passkey, created_at, updated_at FROM mpesa_credentials ORDER BY id ASC LIMIT 1")).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "consumer_key", "consumer_secret", "shortcode", "passkey", "created_at", "updated_at",
		}))

	c, err := NewCredentialsRepository(db).Get(context.Background())

	assert.Nil(t, c)
	assert.ErrorIs(t, err, sql.ErrNoRows)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestCredentialsRepositorySaveInsertsFirstRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM mpesa_credentials")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO mpesa_credentials (consumer_key, consumer_secret, shortcode, passkey) VALUES (?, ?, ?, ?)")).
		WithArgs("key", "secret", "174379", "passkey").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = NewCredentialsRepository(db).Save(context.Background(), "key", "secret", "174379", "passkey")

	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestCredentialsRepositorySaveUpdatesExistingRow(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM mpesa_credentials")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE mpesa_credentials SET consumer_key = ?, consumer_secret = ?, shortcode = ?, passkey = ?")).
		WithArgs("new-key", "new-secret", "600000", "new-passkey").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = NewCredentialsRepository(db).Save(context.Background(), "new-key", "new-secret", "600000", "new-passkey")

	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
