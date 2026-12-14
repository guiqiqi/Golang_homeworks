package memory

import (
	"context"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu     sync.RWMutex
	items  map[int64]order.Order
	ids    []int64
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make(map[int64]order.Order),
		ids:    make([]int64, 0),
		nextID: 1,
	}
}

func (repository *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	value.ID = repository.nextID
	repository.nextID++
	repository.items[value.ID] = cloneOrder(value)
	repository.ids = append(repository.ids, value.ID)

	return cloneOrder(value), nil
}

func (repository *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}

	repository.mu.RLock()
	defer repository.mu.RUnlock()

	value, ok := repository.items[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	return cloneOrder(value), nil
}

func (repository *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	repository.mu.RLock()
	defer repository.mu.RUnlock()

	values := make([]order.Order, 0, len(repository.ids))
	for _, id := range repository.ids {
		values = append(values, cloneOrder(repository.items[id]))
	}

	return values, nil
}

func (repository *OrderRepository) Update(ctx context.Context, value order.Order) (order.Order, error) {
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if _, ok := repository.items[value.ID]; !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	repository.items[value.ID] = cloneOrder(value)

	return cloneOrder(value), nil
}

func cloneOrder(value order.Order) order.Order {
	cloned := value
	cloned.Items = append([]order.Item(nil), value.Items...)
	cloned.History = append([]order.StatusChange(nil), value.History...)

	return cloned
}
