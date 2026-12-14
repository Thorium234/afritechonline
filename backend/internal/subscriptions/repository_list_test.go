package subscriptions

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The real repository query must filter by customer_id, not only the handlers.
func TestRepositoryListFiltersByCustomer(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM subscriptions WHERE 1=1 AND customer_id = ?")).
		WithArgs(uint64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, customer_id, package_id, start_date, expiry_date, status, amount, currency, created_at, updated_at FROM subscriptions WHERE 1=1 AND customer_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?")).
		WithArgs(uint64(1), 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "customer_id", "package_id", "start_date", "expiry_date",
			"status", "amount", "currency", "created_at", "updated_at",
		}).AddRow(10, 1, 5, now, now, StatusActive, 1000.0, "KES", now, now))

	items, total, err := New(db).List(context.Background(), 1, "", 20, 0)

	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	assert.Equal(t, uint64(10), items[0].ID)
	assert.Equal(t, uint64(1), items[0].CustomerID)
	assert.NoError(t, mock.ExpectationsWereMet())
}
