package order

import (
	"context"
	"time"
)

// Repository defines storage and transaction boundaries used by the service.
type Repository interface {
	Create(ctx context.Context, value Order) (Order, error)
	GetByID(ctx context.Context, id int64) (Order, error)
	List(ctx context.Context) ([]Order, error)
	UpdateStatus(ctx context.Context, id int64, status Status, changedAt time.Time) (Order, error)
	WithinTransaction(ctx context.Context, operation func(context.Context, Repository) error) error
}
