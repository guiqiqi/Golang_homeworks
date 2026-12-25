//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestMigrationsUpAndDown(t *testing.T) {
	database := newEmptyTestDatabase(t)

	applyMigrationFiles(t, database.pool, "up")
	require.True(t, tableExists(t, database.pool, "orders"))
	require.True(t, tableExists(t, database.pool, "order_items"))
	require.True(t, tableExists(t, database.pool, "order_status_history"))

	applyMigrationFiles(t, database.pool, "down")
	require.False(t, tableExists(t, database.pool, "orders"))
	require.False(t, tableExists(t, database.pool, "order_items"))
	require.False(t, tableExists(t, database.pool, "order_status_history"))

	applyMigrationFiles(t, database.pool, "up")
	require.True(t, tableExists(t, database.pool, "orders"))
}

func TestOrderRepository_PersistsOrderAndHistory(t *testing.T) {
	database := newMigratedTestDatabase(t)
	orderService := newOrderService(database.pool)

	created := createOrder(t, orderService)
	require.Positive(t, created.ID)
	require.Equal(t, order.StatusNew, created.Status)
	require.Equal(t, int64(350000), created.TotalPrice)
	require.Len(t, created.Items, 2)
	require.Len(t, created.History, 1)

	freshService := newOrderService(database.pool)
	fetched, err := freshService.GetByID(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, created, fetched)

	orders, err := freshService.List(context.Background())
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, created.ID, orders[0].ID)
	require.Equal(t, "Keyboard", orders[0].Items[0].Name)
	require.Equal(t, "Mouse", orders[0].Items[1].Name)

	_, err = freshService.UpdateStatus(context.Background(), created.ID, order.StatusProcessing)
	require.NoError(t, err)
	updated, err := freshService.UpdateStatus(context.Background(), created.ID, order.StatusCompleted)
	require.NoError(t, err)
	require.Equal(t, order.StatusCompleted, updated.Status)

	history, err := newOrderService(database.pool).History(context.Background(), created.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)
}

func TestCreateRollsBackWhenItemInsertFails(t *testing.T) {
	database := newMigratedTestDatabase(t)
	repository := postgres.NewOrderRepository(database.pool)

	_, err := repository.Create(context.Background(), order.Order{
		Items: []order.Item{
			{Name: "Invalid keyboard", Quantity: 0, Price: 150000},
		},
		TotalPrice: 150000,
		Status:     order.StatusNew,
		CreatedAt:  time.Now().UTC(),
	})

	require.Error(t, err)
	require.Zero(t, countRows(t, database.pool, "orders"))
	require.Zero(t, countRows(t, database.pool, "order_items"))
	require.Zero(t, countRows(t, database.pool, "order_status_history"))
}

func TestStatusUpdateRollsBackWhenHistoryInsertFails(t *testing.T) {
	database := newMigratedTestDatabase(t)
	orderService := newOrderService(database.pool)
	created := createOrder(t, orderService)

	_, err := database.pool.Exec(
		context.Background(),
		`CREATE FUNCTION fail_history_insert() RETURNS trigger AS $$
		 BEGIN
		     RAISE EXCEPTION 'forced history insert failure';
		 END;
		 $$ LANGUAGE plpgsql`,
	)
	require.NoError(t, err)
	_, err = database.pool.Exec(
		context.Background(),
		`CREATE TRIGGER fail_history_insert
		 BEFORE INSERT ON order_status_history
		 FOR EACH ROW EXECUTE FUNCTION fail_history_insert()`,
	)
	require.NoError(t, err)

	_, err = orderService.UpdateStatus(context.Background(), created.ID, order.StatusProcessing)
	require.Error(t, err)

	unchanged, err := orderService.GetByID(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, unchanged.Status)
	require.Len(t, unchanged.History, 1)
	require.Equal(t, 1, countRows(t, database.pool, "order_status_history"))
}

func TestCanceledContextReachesPostgreSQL(t *testing.T) {
	database := newMigratedTestDatabase(t)
	orderService := newOrderService(database.pool)
	created := createOrder(t, orderService)
	canceledContext, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := orderService.UpdateStatus(canceledContext, created.ID, order.StatusProcessing)

	require.ErrorIs(t, err, context.Canceled)
	unchanged, err := orderService.GetByID(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, unchanged.Status)
	require.Len(t, unchanged.History, 1)
}

type testDatabase struct {
	pool *pgxpool.Pool
}

func newEmptyTestDatabase(t *testing.T) testDatabase {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("TEST_DATABASE_URL is required for integration tests")
	}

	setupContext, cancelSetup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSetup()

	adminPool, err := pgxpool.New(setupContext, databaseURL)
	require.NoError(t, err)
	require.NoError(t, adminPool.Ping(setupContext))

	schemaName := fmt.Sprintf("order_service_test_%d", time.Now().UnixNano())
	quotedSchema := pgx.Identifier{schemaName}.Sanitize()
	_, err = adminPool.Exec(setupContext, "CREATE SCHEMA "+quotedSchema)
	require.NoError(t, err)

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	require.NoError(t, err)
	poolConfig.MaxConns = 4
	poolConfig.MinConns = 0
	poolConfig.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, "SET search_path TO "+quotedSchema)
		return err
	}

	pool, err := pgxpool.NewWithConfig(setupContext, poolConfig)
	require.NoError(t, err)

	t.Cleanup(func() {
		pool.Close()
		cleanupContext, cancelCleanup := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelCleanup()
		_, cleanupErr := adminPool.Exec(cleanupContext, "DROP SCHEMA "+quotedSchema+" CASCADE")
		require.NoError(t, cleanupErr)
		adminPool.Close()
	})

	return testDatabase{pool: pool}
}

func newMigratedTestDatabase(t *testing.T) testDatabase {
	t.Helper()
	database := newEmptyTestDatabase(t)
	applyMigrationFiles(t, database.pool, "up")
	return database
}

func applyMigrationFiles(t *testing.T, pool *pgxpool.Pool, direction string) {
	t.Helper()
	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	projectRoot := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "../../.."))
	migrationFiles, err := filepath.Glob(filepath.Join(projectRoot, "migrations", "*."+direction+".sql"))
	require.NoError(t, err)
	require.NotEmpty(t, migrationFiles)
	sort.Strings(migrationFiles)
	if direction == "down" {
		sort.Sort(sort.Reverse(sort.StringSlice(migrationFiles)))
	}

	for _, migrationFile := range migrationFiles {
		migrationSQL, readErr := os.ReadFile(migrationFile)
		require.NoError(t, readErr)
		_, execErr := pool.Exec(context.Background(), string(migrationSQL))
		require.NoError(t, execErr, migrationFile)
	}
}

func tableExists(t *testing.T, pool *pgxpool.Pool, tableName string) bool {
	t.Helper()
	var exists bool
	err := pool.QueryRow(
		context.Background(),
		"SELECT to_regclass($1) IS NOT NULL",
		tableName,
	).Scan(&exists)
	require.NoError(t, err)
	return exists
}

func countRows(t *testing.T, pool *pgxpool.Pool, tableName string) int {
	t.Helper()
	query := "SELECT count(*) FROM " + pgx.Identifier{tableName}.Sanitize()
	var count int
	err := pool.QueryRow(context.Background(), query).Scan(&count)
	require.NoError(t, err)
	return count
}

func newOrderService(pool *pgxpool.Pool) *service.OrderService {
	return service.NewOrderService(postgres.NewOrderRepository(pool))
}

func createOrder(t *testing.T, orderService *service.OrderService) order.Order {
	t.Helper()
	created, err := orderService.Create(context.Background(), order.CreateOrderInput{
		Items: []order.Item{
			{Name: "Keyboard", Quantity: 2, Price: 150000},
			{Name: "Mouse", Quantity: 1, Price: 50000},
		},
	})
	require.NoError(t, err)
	return created
}
