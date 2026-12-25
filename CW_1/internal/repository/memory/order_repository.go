package memory

import (
	"context"
	"sync"
	"time"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu            *sync.RWMutex
	items         map[int64]order.Order
	ids           []int64
	nextID        int64
	transactional bool
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		mu:     &sync.RWMutex{},
		items:  make(map[int64]order.Order),
		ids:    make([]int64, 0),
		nextID: 1,
	}
}

func (repository *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}

	repository.lock()
	defer repository.unlock()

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

	repository.rlock()
	defer repository.runlock()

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

	repository.rlock()
	defer repository.runlock()

	values := make([]order.Order, 0, len(repository.ids))
	for _, id := range repository.ids {
		values = append(values, cloneOrder(repository.items[id]))
	}

	return values, nil
}

func (repository *OrderRepository) UpdateStatus(
	ctx context.Context,
	id int64,
	status order.Status,
	changedAt time.Time,
) (order.Order, error) {
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}

	repository.lock()
	defer repository.unlock()

	value, ok := repository.items[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	value.Status = status
	value.History = append(value.History, order.StatusChange{
		Status:    status,
		ChangedAt: changedAt,
	})
	repository.items[id] = cloneOrder(value)

	return cloneOrder(value), nil
}

func (repository *OrderRepository) WithinTransaction(
	ctx context.Context,
	operation func(context.Context, order.Repository) error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	repository.mu.Lock()
	defer repository.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	snapshot := &OrderRepository{
		mu:            repository.mu,
		items:         make(map[int64]order.Order, len(repository.items)),
		ids:           append([]int64(nil), repository.ids...),
		nextID:        repository.nextID,
		transactional: true,
	}
	for id, value := range repository.items {
		snapshot.items[id] = cloneOrder(value)
	}

	if err := operation(ctx, snapshot); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	repository.items = snapshot.items
	repository.ids = snapshot.ids
	repository.nextID = snapshot.nextID

	return nil
}

func (repository *OrderRepository) lock() {
	if !repository.transactional {
		repository.mu.Lock()
	}
}

func (repository *OrderRepository) unlock() {
	if !repository.transactional {
		repository.mu.Unlock()
	}
}

func (repository *OrderRepository) rlock() {
	if !repository.transactional {
		repository.mu.RLock()
	}
}

func (repository *OrderRepository) runlock() {
	if !repository.transactional {
		repository.mu.RUnlock()
	}
}

func cloneOrder(value order.Order) order.Order {
	cloned := value
	cloned.Items = append([]order.Item(nil), value.Items...)
	cloned.History = append([]order.StatusChange(nil), value.History...)

	return cloned
}
