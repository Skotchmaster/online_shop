package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/repo"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeCatalogClient struct {
	products map[string]*cataloggrpc.ProductInfo
	err      error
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

func newTestOrderService() *OrderService {
	return &OrderService{
		Repo:          &repo.GormRepo{},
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
		Repo:          &repo.GormRepo{},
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
		Repo: &repo.GormRepo{},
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
