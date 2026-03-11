package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type fakeCatalogClient struct {
	products           map[string]*cataloggrpc.ProductInfo
	err                error
	incrementCalls     int
	decrementCalls     int
	incrementErr       error
	lastIncrementItems []*cataloggrpc.StockItem
}

func (f *fakeCatalogClient) GetProductsByIDs(_ context.Context, productIDs []string) (*cataloggrpc.GetProductsByIDsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	resp := &cataloggrpc.GetProductsByIDsResponse{Products: make([]*cataloggrpc.ProductInfo, 0, len(productIDs))}
	for _, id := range productIDs {
		if p, ok := f.products[id]; ok {
			resp.Products = append(resp.Products, p)
		}
	}

	return resp, nil
}

func (f *fakeCatalogClient) DecrementStock(_ context.Context, items []*cataloggrpc.StockItem) (*cataloggrpc.DecrementStockResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.decrementCalls++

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
	if f.incrementErr != nil {
		return nil, f.incrementErr
	}
	f.incrementCalls++
	f.lastIncrementItems = items

	for _, item := range items {
		if product, ok := f.products[item.ProductId]; ok {
			product.Count += item.Quantity
		}
	}

	return &cataloggrpc.IncrementStockResponse{}, nil
}

type stubOrderRepo struct {
	createFn func(ctx context.Context, order *models.Order) (*models.Order, error)
	getFn    func(ctx context.Context, id uuid.UUID) (*models.Order, error)
	cancelFn func(ctx context.Context, id uuid.UUID, status models.OrderStatus) (*models.Order, error)
}

func (s *stubOrderRepo) CreateOrder(ctx context.Context, order *models.Order) (*models.Order, error) {
	if s.createFn != nil {
		return s.createFn(ctx, order)
	}
	return order, nil
}

func (s *stubOrderRepo) ListOrders(_ context.Context, _ uuid.UUID, _, _ int) ([]models.Order, error) {
	return nil, nil
}

func (s *stubOrderRepo) GetOrder(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	if s.getFn != nil {
		return s.getFn(ctx, id)
	}
	return nil, gorm.ErrRecordNotFound
}

func (s *stubOrderRepo) UpdateOrder(_ context.Context, _ uuid.UUID, _ models.OrderStatus, _ models.OrderStatus) (*models.Order, error) {
	return nil, nil
}

func (s *stubOrderRepo) CancelOrder(ctx context.Context, id uuid.UUID, status models.OrderStatus) (*models.Order, error) {
	if s.cancelFn != nil {
		return s.cancelFn(ctx, id, status)
	}
	return nil, nil
}

func newTestOrderService() *OrderService {
	return &OrderService{
		Repo:          &stubOrderRepo{},
		CatalogClient: &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{}},
	}
}

func TestCanTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		from     models.OrderStatus
		to       models.OrderStatus
		expected bool
	}{
		{name: "new to paid", from: models.OrderStatusNew, to: models.OrderStatusPaid, expected: true},
		{name: "new to done", from: models.OrderStatusNew, to: models.OrderStatusDone, expected: false},
		{name: "paid to shipped", from: models.OrderStatusPaid, to: models.OrderStatusShipped, expected: true},
		{name: "done to cancelled", from: models.OrderStatusDone, to: models.OrderStatusCancelled, expected: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, canTransition(tt.from, tt.to))
		})
	}
}

func TestOrderService_CreateOrder_Validation(t *testing.T) {
	t.Parallel()

	svc := newTestOrderService()
	ctx := context.Background()
	userID := uuid.New()

	tests := []struct {
		name string
		req  transport.CreateOrderRequest
	}{
		{
			name: "empty items",
			req:  transport.CreateOrderRequest{Items: []transport.CreateOrderItem{}},
		},
		{
			name: "nil product id",
			req: transport.CreateOrderRequest{Items: []transport.CreateOrderItem{
				{ProductID: uuid.Nil, Quantity: 1},
			}},
		},
		{
			name: "non positive quantity",
			req: transport.CreateOrderRequest{Items: []transport.CreateOrderItem{
				{ProductID: uuid.New(), Quantity: 0},
			}},
		},
		{
			name: "product not found in catalog",
			req: transport.CreateOrderRequest{Items: []transport.CreateOrderItem{
				{ProductID: uuid.New(), Quantity: 1},
			}},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			order, err := svc.CreateOrder(ctx, tt.req, userID)
			require.Error(t, err)
			assert.Nil(t, order)
			assert.ErrorIs(t, err, ErrValidation)
		})
	}
}

func TestOrderService_CreateOrder_CatalogError(t *testing.T) {
	t.Parallel()

	svc := &OrderService{
		Repo:          &stubOrderRepo{},
		CatalogClient: &fakeCatalogClient{err: errors.New("catalog unavailable")},
	}

	order, err := svc.CreateOrder(context.Background(), transport.CreateOrderRequest{Items: []transport.CreateOrderItem{{
		ProductID: uuid.New(),
		Quantity:  1,
	}}}, uuid.New())

	require.Error(t, err)
	assert.Nil(t, order)
	assert.ErrorIs(t, err, ErrInternal)
}

func TestOrderService_CreateOrder_InsufficientStock(t *testing.T) {
	t.Parallel()

	productID := uuid.New()
	svc := &OrderService{
		Repo: &stubOrderRepo{},
		CatalogClient: &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
			productID.String(): {ProductId: productID.String(), Price: 100, Count: 1},
		}},
	}

	order, err := svc.CreateOrder(context.Background(), transport.CreateOrderRequest{Items: []transport.CreateOrderItem{{
		ProductID: productID,
		Quantity:  2,
	}}}, uuid.New())

	require.Error(t, err)
	assert.Nil(t, order)
	assert.ErrorIs(t, err, ErrConflict)
}

func TestOrderService_CreateOrder_RestoresStockWhenCreateFails(t *testing.T) {
	t.Parallel()

	productID := uuid.New()
	catalog := &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
		productID.String(): {ProductId: productID.String(), Price: 100, Count: 5},
	}}
	svc := &OrderService{
		Repo: &stubOrderRepo{createFn: func(_ context.Context, _ *models.Order) (*models.Order, error) {
			return nil, errors.New("db error")
		}},
		CatalogClient: catalog,
	}

	order, err := svc.CreateOrder(context.Background(), transport.CreateOrderRequest{Items: []transport.CreateOrderItem{{
		ProductID: productID,
		Quantity:  2,
	}}}, uuid.New())

	require.Error(t, err)
	assert.Nil(t, order)
	assert.Equal(t, uint32(5), catalog.products[productID.String()].Count)
	assert.Equal(t, 1, catalog.incrementCalls)
	require.Len(t, catalog.lastIncrementItems, 1)
	assert.Equal(t, uint32(2), catalog.lastIncrementItems[0].Quantity)
}

func TestOrderService_CancelOrder_RestoresStock(t *testing.T) {
	t.Parallel()

	orderID := uuid.New()
	userID := uuid.New()
	productID := uuid.New()
	catalog := &fakeCatalogClient{products: map[string]*cataloggrpc.ProductInfo{
		productID.String(): {ProductId: productID.String(), Price: 100, Count: 0},
	}}
	storedOrder := &models.Order{
		ID:     orderID,
		UserID: userID,
		Status: models.OrderStatusNew,
		Items: []models.OrderItem{{
			ProductID: productID,
			Quantity:  2,
		}},
	}
	svc := &OrderService{
		Repo: &stubOrderRepo{
			getFn: func(_ context.Context, id uuid.UUID) (*models.Order, error) {
				assert.Equal(t, orderID, id)
				return storedOrder, nil
			},
			cancelFn: func(_ context.Context, id uuid.UUID, status models.OrderStatus) (*models.Order, error) {
				assert.Equal(t, orderID, id)
				assert.Equal(t, models.OrderStatusNew, status)
				cancelled := *storedOrder
				cancelled.Status = models.OrderStatusCancelled
				return &cancelled, nil
			},
		},
		CatalogClient: catalog,
	}

	cancelled, err := svc.CancelOrder(context.Background(), orderID, userID)

	require.NoError(t, err)
	require.NotNil(t, cancelled)
	assert.Equal(t, models.OrderStatusCancelled, cancelled.Status)
	assert.Equal(t, uint32(2), catalog.products[productID.String()].Count)
	assert.Equal(t, 1, catalog.incrementCalls)
}
