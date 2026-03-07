package service

import (
	"context"
	"testing"

	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/repo"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestOrderService() *OrderService {
	return &OrderService{Repo: &repo.GormRepo{}}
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
				{ProductID: uuid.Nil, Quantity: 1, UnitPrice: 100},
			}},
		},
		{
			name: "non positive quantity",
			req: transport.CreateOrderRequest{Items: []transport.CreateOrderItem{
				{ProductID: uuid.New(), Quantity: 0, UnitPrice: 100},
			}},
		},
		{
			name: "negative price",
			req: transport.CreateOrderRequest{Items: []transport.CreateOrderItem{
				{ProductID: uuid.New(), Quantity: 1, UnitPrice: -10},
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
