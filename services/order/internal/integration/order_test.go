package tests

import (
	"context"
	"os"
	"testing"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/repo"
	"github.com/Skotchmaster/online_shop/services/order/internal/service"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type integrationEnv struct {
	db  *gorm.DB
	svc *service.OrderService
}

type fakeCatalogClient struct {
	products map[string]*cataloggrpc.ProductInfo
}

func (f *fakeCatalogClient) GetProductsByIDs(_ context.Context, productIDs []string) (*cataloggrpc.GetProductsByIDsResponse, error) {
	resp := &cataloggrpc.GetProductsByIDsResponse{Products: make([]*cataloggrpc.ProductInfo, 0, len(productIDs))}
	for _, id := range productIDs {
		if p, ok := f.products[id]; ok {
			resp.Products = append(resp.Products, p)
		}
	}
	return resp, nil
}

func (f *fakeCatalogClient) DecrementStock(_ context.Context, items []*cataloggrpc.StockItem) (*cataloggrpc.DecrementStockResponse, error) {
	for _, item := range items {
		product, ok := f.products[item.ProductId]
		if !ok || product.Count < item.Quantity {
			return nil, status.Error(codes.FailedPrecondition, "insufficient stock")
		}
	}

	for _, item := range items {
		f.products[item.ProductId].Count -= item.Quantity
	}

	return &cataloggrpc.DecrementStockResponse{}, nil
}

func (f *fakeCatalogClient) IncrementStock(_ context.Context, items []*cataloggrpc.StockItem) (*cataloggrpc.IncrementStockResponse, error) {
	for _, item := range items {
		product, ok := f.products[item.ProductId]
		if !ok {
			return nil, status.Error(codes.NotFound, "product not found")
		}
		product.Count += item.Quantity
	}

	return &cataloggrpc.IncrementStockResponse{}, nil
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

	productID1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	productID2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	env := &integrationEnv{
		db: db,
		svc: &service.OrderService{
			Repo: &repo.GormRepo{DB: db},
			CatalogClient: &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
				productID1.String(): {ProductId: productID1.String(), Price: 100, Count: 100},
				productID2.String(): {ProductId: productID2.String(), Price: 50, Count: 100},
			}},
		},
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
			{ProductID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Quantity: 2},
			{ProductID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), Quantity: 1},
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
		Items: []transport.CreateOrderItem{{ProductID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Quantity: 1}},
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
		Items: []transport.CreateOrderItem{{ProductID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Quantity: 1}},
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

	catalog := env.svc.CatalogClient.(*fakeCatalogClient)
	assert.Equal(t, uint32(100), catalog.products["11111111-1111-1111-1111-111111111111"].Count)
}

func TestOrderService_CreateOrder_InsufficientStock(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()

	env.svc.CatalogClient = &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
		uuid.MustParse("11111111-1111-1111-1111-111111111111").String(): {
			ProductId: "11111111-1111-1111-1111-111111111111",
			Price:     100,
			Count:     1,
		},
	}}

	created, err := env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{{
			ProductID: uuid.MustParse("11111111-1111-1111-1111-111111111111"),
			Quantity:  2,
		}},
	}, userID)

	require.Error(t, err)
	assert.Nil(t, created)
	assert.ErrorIs(t, err, service.ErrConflict)
}

func TestOrderService_CreateOrder_DecrementsStock(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()
	productID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	env.svc.CatalogClient = &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
		productID.String(): {
			ProductId: productID.String(),
			Price:     100,
			Count:     1,
		},
	}}

	created, err := env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{{ProductID: productID, Quantity: 1}},
	}, userID)
	require.NoError(t, err)
	require.NotNil(t, created)

	created, err = env.svc.CreateOrder(ctx, transport.CreateOrderRequest{
		Items: []transport.CreateOrderItem{{ProductID: productID, Quantity: 1}},
	}, userID)
	require.Error(t, err)
	assert.Nil(t, created)
	assert.ErrorIs(t, err, service.ErrConflict)
}
