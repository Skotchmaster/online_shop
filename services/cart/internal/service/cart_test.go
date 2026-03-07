package service

import (
	"context"
	"testing"

	"github.com/Skotchmaster/online_shop/services/cart/internal/models"
	"github.com/Skotchmaster/online_shop/services/cart/internal/repo"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCartService() *CartService {
	return &CartService{Repo: &repo.GormRepo{}}
}

func TestCartService_AddToCart_Validation(t *testing.T) {
	t.Parallel()

	svc := newTestCartService()
	ctx := context.Background()
	userID := uuid.New()

	tests := []struct {
		name string
		item *models.CartItem
	}{
		{
			name: "empty product id",
			item: &models.CartItem{UserID: userID, ProductID: uuid.Nil, Quantity: 1},
		},
		{
			name: "zero quantity",
			item: &models.CartItem{UserID: userID, ProductID: uuid.New(), Quantity: 0},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := svc.AddToCart(ctx, tt.item)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrValidation)
		})
	}
}

func TestCartService_DeleteOneFromCart_Validation(t *testing.T) {
	t.Parallel()

	svc := newTestCartService()

	deleted, item, err := svc.DeleteOneFromCart(context.Background(), uuid.Nil, uuid.New())
	require.Error(t, err)
	assert.False(t, deleted)
	assert.Nil(t, item)
	assert.ErrorIs(t, err, ErrValidation)
}
