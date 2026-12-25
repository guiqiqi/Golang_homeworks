package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/order-service/internal/order"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	pool *pgxpool.Pool
	tx   pgx.Tx
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (repository *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	if repository.tx != nil {
		return repository.create(ctx, value)
	}

	var created order.Order
	err := repository.WithinTransaction(ctx, func(transactionContext context.Context, transactionalRepository order.Repository) error {
		var createErr error
		created, createErr = transactionalRepository.Create(transactionContext, value)
		return createErr
	})
	if err != nil {
		return order.Order{}, err
	}

	return created, nil
}

func (repository *OrderRepository) create(ctx context.Context, value order.Order) (order.Order, error) {
	createdAt := value.CreatedAt
	status := order.StatusNew
	err := repository.queryRow(
		ctx,
		`INSERT INTO orders (total_price, status, created_at)
		 VALUES ($1, $2, $3)
		 RETURNING id, created_at`,
		value.TotalPrice,
		status,
		createdAt,
	).Scan(&value.ID, &createdAt)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert order: %w", err)
	}

	for position, item := range value.Items {
		_, err = repository.exec(
			ctx,
			`INSERT INTO order_items (order_id, position, name, quantity, price)
			 VALUES ($1, $2, $3, $4, $5)`,
			value.ID,
			position,
			item.Name,
			item.Quantity,
			item.Price,
		)
		if err != nil {
			return order.Order{}, fmt.Errorf("insert order item: %w", err)
		}
	}

	initialHistory := order.StatusChange{Status: status, ChangedAt: createdAt}
	_, err = repository.exec(
		ctx,
		`INSERT INTO order_status_history (order_id, status, changed_at)
		 VALUES ($1, $2, $3)`,
		value.ID,
		status,
		createdAt,
	)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert initial status history: %w", err)
	}

	created := value
	created.CreatedAt = createdAt
	created.Status = status
	created.Items = append([]order.Item(nil), value.Items...)
	created.History = []order.StatusChange{initialHistory}

	return created, nil
}

func (repository *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return repository.getByID(ctx, id, repository.tx != nil)
}

func (repository *OrderRepository) getByID(ctx context.Context, id int64, lock bool) (order.Order, error) {
	query := `SELECT id, total_price, status, created_at FROM orders WHERE id = $1`
	if lock {
		query += " FOR UPDATE"
	}

	value, err := scanOrder(repository.queryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("select order: %w", err)
	}

	if err := repository.loadRelations(ctx, &value); err != nil {
		return order.Order{}, err
	}

	return value, nil
}

func (repository *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	rows, err := repository.query(
		ctx,
		`SELECT id, total_price, status, created_at FROM orders ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	values := make([]order.Order, 0)
	for rows.Next() {
		value, scanErr := scanOrder(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan order: %w", scanErr)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	if len(values) == 0 {
		return values, nil
	}

	orderByID := make(map[int64]*order.Order, len(values))
	orderIDs := make([]int64, 0, len(values))
	for index := range values {
		orderByID[values[index].ID] = &values[index]
		orderIDs = append(orderIDs, values[index].ID)
	}

	if err := repository.loadItems(ctx, orderIDs, orderByID); err != nil {
		return nil, err
	}
	if err := repository.loadHistory(ctx, orderIDs, orderByID); err != nil {
		return nil, err
	}

	return values, nil
}

func (repository *OrderRepository) UpdateStatus(
	ctx context.Context,
	id int64,
	status order.Status,
	changedAt time.Time,
) (order.Order, error) {
	if repository.tx == nil {
		return order.Order{}, errors.New("status update must run in a transaction")
	}

	commandTag, err := repository.exec(
		ctx,
		`UPDATE orders SET status = $2 WHERE id = $1`,
		id,
		status,
	)
	if err != nil {
		return order.Order{}, fmt.Errorf("update order status: %w", err)
	}
	if commandTag.RowsAffected() == 0 {
		return order.Order{}, order.ErrOrderNotFound
	}

	_, err = repository.exec(
		ctx,
		`INSERT INTO order_status_history (order_id, status, changed_at)
		 VALUES ($1, $2, $3)`,
		id,
		status,
		changedAt,
	)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert status history: %w", err)
	}

	return repository.getByID(ctx, id, false)
}

func (repository *OrderRepository) WithinTransaction(
	ctx context.Context,
	operation func(context.Context, order.Repository) error,
) error {
	if repository.tx != nil {
		return operation(ctx, repository)
	}

	transaction, err := repository.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		rollbackContext, cancelRollback := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelRollback()
		_ = transaction.Rollback(rollbackContext)
	}()

	transactionalRepository := &OrderRepository{pool: repository.pool, tx: transaction}
	if err := operation(ctx, transactionalRepository); err != nil {
		return err
	}
	if err := transaction.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func (repository *OrderRepository) loadRelations(ctx context.Context, value *order.Order) error {
	orderIDs := []int64{value.ID}
	orderByID := map[int64]*order.Order{value.ID: value}
	if err := repository.loadItems(ctx, orderIDs, orderByID); err != nil {
		return err
	}
	return repository.loadHistory(ctx, orderIDs, orderByID)
}

func (repository *OrderRepository) loadItems(
	ctx context.Context,
	orderIDs []int64,
	orderByID map[int64]*order.Order,
) error {
	rows, err := repository.query(
		ctx,
		`SELECT order_id, name, quantity, price
		 FROM order_items
		 WHERE order_id = ANY($1)
		 ORDER BY order_id, position`,
		orderIDs,
	)
	if err != nil {
		return fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID int64
		var item order.Item
		if err := rows.Scan(&orderID, &item.Name, &item.Quantity, &item.Price); err != nil {
			return fmt.Errorf("scan order item: %w", err)
		}
		orderByID[orderID].Items = append(orderByID[orderID].Items, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate order items: %w", err)
	}

	return nil
}

func (repository *OrderRepository) loadHistory(
	ctx context.Context,
	orderIDs []int64,
	orderByID map[int64]*order.Order,
) error {
	rows, err := repository.query(
		ctx,
		`SELECT order_id, status, changed_at
		 FROM order_status_history
		 WHERE order_id = ANY($1)
		 ORDER BY order_id, changed_at, id`,
		orderIDs,
	)
	if err != nil {
		return fmt.Errorf("list status history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID int64
		var status string
		var change order.StatusChange
		if err := rows.Scan(&orderID, &status, &change.ChangedAt); err != nil {
			return fmt.Errorf("scan status history: %w", err)
		}
		change.Status = order.Status(status)
		orderByID[orderID].History = append(orderByID[orderID].History, change)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate status history: %w", err)
	}

	return nil
}

func (repository *OrderRepository) query(ctx context.Context, query string, arguments ...any) (pgx.Rows, error) {
	if repository.tx != nil {
		return repository.tx.Query(ctx, query, arguments...)
	}
	return repository.pool.Query(ctx, query, arguments...)
}

func (repository *OrderRepository) queryRow(ctx context.Context, query string, arguments ...any) pgx.Row {
	if repository.tx != nil {
		return repository.tx.QueryRow(ctx, query, arguments...)
	}
	return repository.pool.QueryRow(ctx, query, arguments...)
}

func (repository *OrderRepository) exec(
	ctx context.Context,
	query string,
	arguments ...any,
) (pgconn.CommandTag, error) {
	if repository.tx != nil {
		return repository.tx.Exec(ctx, query, arguments...)
	}
	return repository.pool.Exec(ctx, query, arguments...)
}

func scanOrder(row pgx.Row) (order.Order, error) {
	var value order.Order
	var status string
	err := row.Scan(&value.ID, &value.TotalPrice, &status, &value.CreatedAt)
	value.Status = order.Status(status)
	return value, err
}
