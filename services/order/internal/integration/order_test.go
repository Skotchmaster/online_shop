package tests

import (
	"context"
	"os"
	"testing"

	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/repo"
	"github.com/Skotchmaster/online_shop/services/order/internal/service"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type integrationEnv struct {
	db  *gorm.DB
	svc *service.OrderService
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	dsn := os.Getenv("ORDER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("ORDER_TEST_DATABASE_URL is required for tests")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Order{}, &models.OrderItem{}))

	env := &integrationEnv{
		db:  db,
		svc: &service.OrderService{Repo: &repo.GormRepo{DB: db}},
	}

	t.Cleanup(func() {
		truncateTables(t, db)
	})

	return env
}

func truncateTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	err := db.Exec("TRUNCATE TABLE order_items, orders RESTART IDENTITY CASCADE").Error
	require.NoError(t, err)
}

func TestOrderService_CreateOrder_ListOrders_GetOrder(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()

	created, err := env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{
			{ProductID: uuid.New(), Quantity: 2, UnitPrice: 100},
			{ProductID: uuid.New(), Quantity: 1, UnitPrice: 50},
		},
	}, userID)
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, models.OrderStatusNew, created.Status)
	assert.Equal(t, int64(250), created.Total)
	require.Len(t, created.Items, 2)

	orders, err := env.svc.ListOrders(ctx, userID, 10, 0)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	assert.Equal(t, created.ID, orders[0].ID)

	got, err := env.svc.GetOrder(ctx, created.ID, userID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, created.ID, got.ID)
}

func TestOrderService_UpdateOrder_TransitionsAndConflicts(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()

	created, err := env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{{ProductID: uuid.New(), Quantity: 1, UnitPrice: 100}},
	}, userID)
	require.NoError(t, err)

	updated, err := env.svc.UpdateOrder(ctx, created.ID, models.OrderStatusPaid)
	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, models.OrderStatusPaid, updated.Status)

	conflicted, err := env.svc.UpdateOrder(ctx, created.ID, models.OrderStatusNew)
	require.Error(t, err)
	assert.Nil(t, conflicted)
	assert.ErrorIs(t, err, service.ErrConflict)
}

func TestOrderService_CancelOrder_ForbiddenAndSuccess(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	ownerID := uuid.New()
	otherUserID := uuid.New()

	created, err := env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{{ProductID: uuid.New(), Quantity: 1, UnitPrice: 100}},
	}, ownerID)
	require.NoError(t, err)

	forbidden, err := env.svc.CancelOrder(ctx, created.ID, otherUserID)
	require.Error(t, err)
	assert.Nil(t, forbidden)
	assert.ErrorIs(t, err, service.ErrForbidden)

	cancelled, err := env.svc.CancelOrder(ctx, created.ID, ownerID)
	require.NoError(t, err)
	require.NotNil(t, cancelled)
	assert.Equal(t, models.OrderStatusCancelled, cancelled.Status)
}
