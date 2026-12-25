package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

var errRepository = errors.New("repository failure")

type repositoryStub struct {
	orders           map[int64]order.Order
	nextID           int64
	createErr        error
	getErr           error
	listErr          error
	updateErr        error
	transactionCount int
}

func newRepositoryStub(values ...order.Order) *repositoryStub {
	repository := &repositoryStub{
		orders: make(map[int64]order.Order),
		nextID: 1,
	}
	for _, value := range values {
		repository.orders[value.ID] = cloneOrder(value)
		if value.ID >= repository.nextID {
			repository.nextID = value.ID + 1
		}
	}

	return repository
}

func (repository *repositoryStub) Create(_ context.Context, value order.Order) (order.Order, error) {
	if repository.createErr != nil {
		return order.Order{}, repository.createErr
	}

	value.ID = repository.nextID
	repository.nextID++
	repository.orders[value.ID] = cloneOrder(value)

	return cloneOrder(value), nil
}

func (repository *repositoryStub) GetByID(_ context.Context, id int64) (order.Order, error) {
	if repository.getErr != nil {
		return order.Order{}, repository.getErr
	}

	value, ok := repository.orders[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	return cloneOrder(value), nil
}

func (repository *repositoryStub) List(_ context.Context) ([]order.Order, error) {
	if repository.listErr != nil {
		return nil, repository.listErr
	}

	values := make([]order.Order, 0, len(repository.orders))
	for _, value := range repository.orders {
		values = append(values, cloneOrder(value))
	}

	return values, nil
}

func (repository *repositoryStub) UpdateStatus(
	_ context.Context,
	id int64,
	status order.Status,
	changedAt time.Time,
) (order.Order, error) {
	if repository.updateErr != nil {
		return order.Order{}, repository.updateErr
	}

	value, ok := repository.orders[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}

	value.Status = status
	value.History = append(value.History, order.StatusChange{
		Status:    status,
		ChangedAt: changedAt,
	})
	repository.orders[id] = cloneOrder(value)

	return cloneOrder(value), nil
}

func (repository *repositoryStub) WithinTransaction(
	ctx context.Context,
	operation func(context.Context, order.Repository) error,
) error {
	repository.transactionCount++
	return operation(ctx, repository)
}

func TestOrderService_UpdateStatusUsesTransaction(t *testing.T) {
	t.Parallel()

	repository := newRepositoryStub(order.Order{
		ID:     1,
		Status: order.StatusNew,
		History: []order.StatusChange{
			{Status: order.StatusNew, ChangedAt: time.Now().UTC()},
		},
	})
	orderService := service.NewOrderService(repository)

	_, err := orderService.UpdateStatus(context.Background(), 1, order.StatusProcessing)

	require.NoError(t, err)
	require.Equal(t, 1, repository.transactionCount)
}

func TestOrderService_CreateDoesNotMutateBeforeRepository(t *testing.T) {
	t.Parallel()

	items := []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}}
	repository := newRepositoryStub()
	orderService := service.NewOrderService(repository)

	created, err := orderService.Create(context.Background(), order.CreateOrderInput{Items: items})
	require.NoError(t, err)

	items[0].Name = "Mouse"
	stored, err := orderService.GetByID(context.Background(), created.ID)

	require.NoError(t, err)
	require.Equal(t, "Keyboard", stored.Items[0].Name)
}

func TestOrderService_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		input       order.CreateOrderInput
		repository  *repositoryStub
		wantErr     error
		wantMessage string
		wantTotal   int64
	}{
		{
			name: "valid order calculates total price",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 2, Price: 500_000},
				{Name: "Mouse", Quantity: 1, Price: 250_000},
			}},
			repository: newRepositoryStub(),
			wantTotal:  1_250_000,
		},
		{
			name:       "items are required",
			input:      order.CreateOrderInput{},
			repository: newRepositoryStub(),
			wantErr:    order.ErrInvalidOrder,
		},
		{
			name: "name must not be empty",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "", Quantity: 1, Price: 100},
			}},
			repository:  newRepositoryStub(),
			wantErr:     order.ErrInvalidOrder,
			wantMessage: "items[0].name must not be empty",
		},
		{
			name: "name must contain a non-space character",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "   ", Quantity: 1, Price: 100},
			}},
			repository: newRepositoryStub(),
			wantErr:    order.ErrInvalidOrder,
		},
		{
			name: "quantity must be greater than zero",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 0, Price: 100},
			}},
			repository:  newRepositoryStub(),
			wantErr:     order.ErrInvalidOrder,
			wantMessage: "items[0].quantity must be greater than zero",
		},
		{
			name: "negative quantity is invalid",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: -1, Price: 100},
			}},
			repository: newRepositoryStub(),
			wantErr:    order.ErrInvalidOrder,
		},
		{
			name: "price must be greater than zero",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 1, Price: 0},
			}},
			repository:  newRepositoryStub(),
			wantErr:     order.ErrInvalidOrder,
			wantMessage: "items[0].price must be greater than zero",
		},
		{
			name: "negative price is invalid",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 1, Price: -1},
			}},
			repository: newRepositoryStub(),
			wantErr:    order.ErrInvalidOrder,
		},
		{
			name: "total price overflow is invalid",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Large order", Quantity: 2, Price: 9_223_372_036_854_775_807},
			}},
			repository: newRepositoryStub(),
			wantErr:    order.ErrInvalidOrder,
		},
		{
			name: "repository error is returned",
			input: order.CreateOrderInput{Items: []order.Item{
				{Name: "Keyboard", Quantity: 1, Price: 100},
			}},
			repository: &repositoryStub{createErr: errRepository},
			wantErr:    errRepository,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			orderService := service.NewOrderService(testCase.repository)
			created, err := orderService.Create(context.Background(), testCase.input)

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				require.Empty(t, created)
				if testCase.wantMessage != "" {
					require.EqualError(t, err, testCase.wantMessage)
				}
				return
			}

			require.NoError(t, err)
			require.Equal(t, int64(1), created.ID)
			require.Equal(t, testCase.wantTotal, created.TotalPrice)
			require.Equal(t, order.StatusNew, created.Status)
			require.Equal(t, testCase.input.Items, created.Items)
			require.WithinDuration(t, time.Now(), created.CreatedAt, time.Second)
			require.Len(t, created.History, 1)
			require.Equal(t, order.StatusNew, created.History[0].Status)
			require.WithinDuration(t, created.CreatedAt, created.History[0].ChangedAt, time.Millisecond)

			testCase.input.Items[0].Name = "changed"
			stored, err := orderService.GetByID(context.Background(), created.ID)
			require.NoError(t, err)
			require.NotEqual(t, "changed", stored.Items[0].Name)
		})
	}
}

func TestOrderService_GetByID(t *testing.T) {
	t.Parallel()

	existing := order.Order{ID: 1, Status: order.StatusNew}
	testCases := []struct {
		name       string
		id         int64
		repository *repositoryStub
		wantErr    error
	}{
		{
			name:       "existing order is returned",
			id:         1,
			repository: newRepositoryStub(existing),
		},
		{
			name:       "missing order returns domain error",
			id:         404,
			repository: newRepositoryStub(existing),
			wantErr:    order.ErrOrderNotFound,
		},
		{
			name:       "repository error is returned",
			id:         1,
			repository: &repositoryStub{getErr: errRepository},
			wantErr:    errRepository,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			orderService := service.NewOrderService(testCase.repository)
			value, err := orderService.GetByID(context.Background(), testCase.id)

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				require.Empty(t, value)
				return
			}

			require.NoError(t, err)
			require.Equal(t, existing, value)
		})
	}
}

func TestOrderService_List(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		repository *repositoryStub
		wantErr    error
		wantCount  int
	}{
		{
			name:       "empty storage returns empty list",
			repository: newRepositoryStub(),
			wantCount:  0,
		},
		{
			name:       "orders are returned",
			repository: newRepositoryStub(order.Order{ID: 1, Status: order.StatusNew}, order.Order{ID: 2, Status: order.StatusProcessing}),
			wantCount:  2,
		},
		{
			name:       "repository error is returned",
			repository: &repositoryStub{listErr: errRepository},
			wantErr:    errRepository,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			orderService := service.NewOrderService(testCase.repository)
			values, err := orderService.List(context.Background())

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				require.Nil(t, values)
				return
			}

			require.NoError(t, err)
			require.Len(t, values, testCase.wantCount)
		})
	}
}

func TestOrderService_UpdateStatus(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		currentStatus    order.Status
		requestedStatus  order.Status
		id               int64
		updateErr        error
		wantErr          error
		wantStatus       order.Status
		wantHistoryCount int
	}{
		{
			name:             "new can move to processing",
			currentStatus:    order.StatusNew,
			requestedStatus:  order.StatusProcessing,
			id:               1,
			wantStatus:       order.StatusProcessing,
			wantHistoryCount: 2,
		},
		{
			name:             "new can be cancelled",
			currentStatus:    order.StatusNew,
			requestedStatus:  order.StatusCancelled,
			id:               1,
			wantStatus:       order.StatusCancelled,
			wantHistoryCount: 2,
		},
		{
			name:             "processing can complete",
			currentStatus:    order.StatusProcessing,
			requestedStatus:  order.StatusCompleted,
			id:               1,
			wantStatus:       order.StatusCompleted,
			wantHistoryCount: 2,
		},
		{
			name:             "processing can be cancelled",
			currentStatus:    order.StatusProcessing,
			requestedStatus:  order.StatusCancelled,
			id:               1,
			wantStatus:       order.StatusCancelled,
			wantHistoryCount: 2,
		},
		{
			name:            "new cannot complete",
			currentStatus:   order.StatusNew,
			requestedStatus: order.StatusCompleted,
			id:              1,
			wantErr:         order.ErrInvalidStatusTransition,
			wantStatus:      order.StatusNew,
		},
		{
			name:            "processing cannot return to new",
			currentStatus:   order.StatusProcessing,
			requestedStatus: order.StatusNew,
			id:              1,
			wantErr:         order.ErrInvalidStatusTransition,
			wantStatus:      order.StatusProcessing,
		},
		{
			name:            "completed is terminal",
			currentStatus:   order.StatusCompleted,
			requestedStatus: order.StatusProcessing,
			id:              1,
			wantErr:         order.ErrInvalidStatusTransition,
			wantStatus:      order.StatusCompleted,
		},
		{
			name:            "cancelled is terminal",
			currentStatus:   order.StatusCancelled,
			requestedStatus: order.StatusProcessing,
			id:              1,
			wantErr:         order.ErrInvalidStatusTransition,
			wantStatus:      order.StatusCancelled,
		},
		{
			name:            "same status is not a transition",
			currentStatus:   order.StatusNew,
			requestedStatus: order.StatusNew,
			id:              1,
			wantErr:         order.ErrInvalidStatusTransition,
			wantStatus:      order.StatusNew,
		},
		{
			name:            "unknown target status is invalid",
			currentStatus:   order.StatusNew,
			requestedStatus: "archived",
			id:              1,
			wantErr:         order.ErrInvalidStatus,
			wantStatus:      order.StatusNew,
		},
		{
			name:            "missing order is not found",
			currentStatus:   order.StatusNew,
			requestedStatus: order.StatusProcessing,
			id:              404,
			wantErr:         order.ErrOrderNotFound,
		},
		{
			name:            "repository update error is returned",
			currentStatus:   order.StatusNew,
			requestedStatus: order.StatusProcessing,
			id:              1,
			updateErr:       errRepository,
			wantErr:         errRepository,
			wantStatus:      order.StatusNew,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			createdAt := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
			existing := order.Order{
				ID:        1,
				Status:    testCase.currentStatus,
				CreatedAt: createdAt,
				History: []order.StatusChange{
					{Status: testCase.currentStatus, ChangedAt: createdAt},
				},
			}
			repository := newRepositoryStub(existing)
			repository.updateErr = testCase.updateErr
			orderService := service.NewOrderService(repository)

			value, err := orderService.UpdateStatus(context.Background(), testCase.id, testCase.requestedStatus)

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				require.Empty(t, value)
				if testCase.id != 1 {
					return
				}

				stored, getErr := orderService.GetByID(context.Background(), 1)
				require.NoError(t, getErr)
				require.Equal(t, testCase.wantStatus, stored.Status)
				require.Len(t, stored.History, 1)
				return
			}

			require.NoError(t, err)
			require.Equal(t, testCase.wantStatus, value.Status)
			require.Len(t, value.History, testCase.wantHistoryCount)
			require.Equal(t, testCase.requestedStatus, value.History[len(value.History)-1].Status)
			require.WithinDuration(t, time.Now(), value.History[len(value.History)-1].ChangedAt, time.Second)
		})
	}
}

func TestOrderService_History(t *testing.T) {
	t.Parallel()

	first := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	third := first.Add(2 * time.Hour)

	testCases := []struct {
		name       string
		id         int64
		order      *order.Order
		repository *repositoryStub
		wantErr    error
		want       []order.Status
	}{
		{
			name: "history is returned in chronological order",
			id:   1,
			order: &order.Order{
				ID: 1,
				History: []order.StatusChange{
					{Status: order.StatusProcessing, ChangedAt: second},
					{Status: order.StatusNew, ChangedAt: first},
					{Status: order.StatusCompleted, ChangedAt: third},
				},
			},
			repository: newRepositoryStub(order.Order{
				ID: 1,
				History: []order.StatusChange{
					{Status: order.StatusProcessing, ChangedAt: second},
					{Status: order.StatusNew, ChangedAt: first},
					{Status: order.StatusCompleted, ChangedAt: third},
				},
			}),
			want: []order.Status{order.StatusNew, order.StatusProcessing, order.StatusCompleted},
		},
		{
			name:       "missing order is not found",
			id:         404,
			repository: newRepositoryStub(),
			wantErr:    order.ErrOrderNotFound,
		},
		{
			name:       "repository error is returned",
			id:         1,
			repository: &repositoryStub{getErr: errRepository},
			wantErr:    errRepository,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			orderService := service.NewOrderService(testCase.repository)
			history, err := orderService.History(context.Background(), testCase.id)

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
				require.Nil(t, history)
				return
			}

			require.NoError(t, err)
			require.Len(t, history, len(testCase.want))
			for index := range testCase.want {
				require.Equal(t, testCase.want[index], history[index].Status)
			}

			history[0].Status = "changed"
			unchanged, err := orderService.History(context.Background(), testCase.id)
			require.NoError(t, err)
			require.Equal(t, testCase.want[0], unchanged[0].Status)
		})
	}
}

func cloneOrder(value order.Order) order.Order {
	cloned := value
	cloned.Items = append([]order.Item(nil), value.Items...)
	cloned.History = append([]order.StatusChange(nil), value.History...)
	return cloned
}
