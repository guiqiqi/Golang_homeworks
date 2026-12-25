package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (orderService *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	totalPrice, err := calculateTotalPrice(input.Items)
	if err != nil {
		return order.Order{}, err
	}

	createdAt := time.Now().UTC()
	value := order.Order{
		Items:      append([]order.Item(nil), input.Items...),
		TotalPrice: totalPrice,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History: []order.StatusChange{
			{
				Status:    order.StatusNew,
				ChangedAt: createdAt,
			},
		},
	}

	return orderService.repository.Create(ctx, value)
}

func (orderService *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return orderService.repository.GetByID(ctx, id)
}

func (orderService *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return orderService.repository.List(ctx)
}

func (orderService *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	if !status.Valid() {
		return order.Order{}, fmt.Errorf("%w: %q", order.ErrInvalidStatus, status)
	}

	var updated order.Order
	err := orderService.repository.WithinTransaction(ctx, func(transactionContext context.Context, repository order.Repository) error {
		current, currentErr := repository.GetByID(transactionContext, id)
		if currentErr != nil {
			return currentErr
		}

		if !current.Status.CanTransitionTo(status) {
			return fmt.Errorf(
				"%w: %s -> %s",
				order.ErrInvalidStatusTransition,
				current.Status,
				status,
			)
		}

		var updateErr error
		updated, updateErr = repository.UpdateStatus(
			transactionContext,
			id,
			status,
			time.Now().UTC(),
		)
		return updateErr
	})
	if err != nil {
		return order.Order{}, err
	}

	return updated, nil
}

func (orderService *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	value, err := orderService.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	history := append([]order.StatusChange(nil), value.History...)
	sort.SliceStable(history, func(leftIndex, rightIndex int) bool {
		return history[leftIndex].ChangedAt.Before(history[rightIndex].ChangedAt)
	})

	return history, nil
}

func calculateTotalPrice(items []order.Item) (int64, error) {
	if len(items) == 0 {
		return 0, &order.ValidationError{
			Field:   "items",
			Message: "must contain at least one item",
		}
	}

	var totalPrice int64
	for index, item := range items {
		if strings.TrimSpace(item.Name) == "" {
			return 0, &order.ValidationError{
				Field:   fmt.Sprintf("items[%d].name", index),
				Message: "must not be empty",
			}
		}

		if item.Quantity <= 0 {
			return 0, &order.ValidationError{
				Field:   fmt.Sprintf("items[%d].quantity", index),
				Message: "must be greater than zero",
			}
		}

		if item.Price <= 0 {
			return 0, &order.ValidationError{
				Field:   fmt.Sprintf("items[%d].price", index),
				Message: "must be greater than zero",
			}
		}

		if item.Price > (math.MaxInt64-totalPrice)/int64(item.Quantity) {
			return 0, &order.ValidationError{
				Field:   "total_price",
				Message: "exceeds the supported maximum",
			}
		}

		totalPrice += item.Price * int64(item.Quantity)
	}

	return totalPrice, nil
}
