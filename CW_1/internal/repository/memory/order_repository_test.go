package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"github.com/stretchr/testify/require"
)

func TestWithinTransactionRollsBackOnError(t *testing.T) {
	repository := memory.NewOrderRepository()
	created, err := repository.Create(context.Background(), newOrder())
	require.NoError(t, err)
	expectedError := errors.New("forced transaction failure")

	err = repository.WithinTransaction(context.Background(), func(ctx context.Context, transactional order.Repository) error {
		_, updateErr := transactional.UpdateStatus(ctx, created.ID, order.StatusProcessing, time.Now().UTC())
		require.NoError(t, updateErr)
		return expectedError
	})

	require.ErrorIs(t, err, expectedError)
	stored, err := repository.GetByID(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, stored.Status)
	require.Len(t, stored.History, 1)
}

func TestWithinTransactionCommitsStatusAndHistory(t *testing.T) {
	repository := memory.NewOrderRepository()
	created, err := repository.Create(context.Background(), newOrder())
	require.NoError(t, err)
	changedAt := time.Now().UTC()

	err = repository.WithinTransaction(context.Background(), func(ctx context.Context, transactional order.Repository) error {
		_, updateErr := transactional.UpdateStatus(ctx, created.ID, order.StatusProcessing, changedAt)
		return updateErr
	})

	require.NoError(t, err)
	stored, err := repository.GetByID(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, stored.Status)
	require.Len(t, stored.History, 2)
	require.Equal(t, changedAt, stored.History[1].ChangedAt)
}

func TestCanceledContextIsRejected(t *testing.T) {
	repository := memory.NewOrderRepository()
	created, err := repository.Create(context.Background(), newOrder())
	require.NoError(t, err)
	canceledContext, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = repository.GetByID(canceledContext, created.ID)

	require.ErrorIs(t, err, context.Canceled)
}

func newOrder() order.Order {
	now := time.Now().UTC()
	return order.Order{
		Items:      []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}},
		TotalPrice: 500000,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}
}
