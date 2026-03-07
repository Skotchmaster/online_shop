package tests

import (
	"context"
	"os"
	"testing"

	"github.com/Skotchmaster/online_shop/services/cart/internal/models"
	"github.com/Skotchmaster/online_shop/services/cart/internal/repo"
	"github.com/Skotchmaster/online_shop/services/cart/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type integrationEnv struct {
	db  *gorm.DB
	svc *service.CartService
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	dsn := os.Getenv("CART_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CART_TEST_DATABASE_URL is required for tests")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CartItem{}))

	env := &integrationEnv{
		db:  db,
		svc: &service.CartService{Repo: &repo.GormRepo{DB: db}},
	}

	t.Cleanup(func() {
		truncateTables(t, db)
	})

	return env
}

func truncateTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	err := db.Exec("TRUNCATE TABLE cart_items RESTART IDENTITY CASCADE").Error
	require.NoError(t, err)
}

func TestCartService_AddToCart_AndGetCart(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()
	productID := uuid.New()

	require.NoError(t, env.svc.AddToCart(ctx, &models.CartItem{UserID: userID, ProductID: productID, Quantity: 1}))
	require.NoError(t, env.svc.AddToCart(ctx, &models.CartItem{UserID: userID, ProductID: productID, Quantity: 1}))

	items, err := env.svc.GetCart(ctx, userID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, productID, items[0].ProductID)
	assert.Equal(t, uint(2), items[0].Quantity)
}

func TestCartService_DeleteOneFromCart_DecrementsAndDeletes(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()
	productID := uuid.New()

	require.NoError(t, env.svc.AddToCart(ctx, &models.CartItem{UserID: userID, ProductID: productID, Quantity: 2}))

	deleted, item, err := env.svc.DeleteOneFromCart(ctx, productID, userID)
	require.NoError(t, err)
	assert.False(t, deleted)
	require.NotNil(t, item)
	assert.Equal(t, uint(1), item.Quantity)

	deleted, item, err = env.svc.DeleteOneFromCart(ctx, productID, userID)
	require.NoError(t, err)
	assert.True(t, deleted)
	require.NotNil(t, item)

	items, err := env.svc.GetCart(ctx, userID)
	require.NoError(t, err)
	assert.Len(t, items, 0)
}

func TestCartService_DeleteAllFromCart_ClearsItems(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()
	userID := uuid.New()

	require.NoError(t, env.svc.AddToCart(ctx, &models.CartItem{UserID: userID, ProductID: uuid.New(), Quantity: 1}))
	require.NoError(t, env.svc.AddToCart(ctx, &models.CartItem{UserID: userID, ProductID: uuid.New(), Quantity: 3}))

	require.NoError(t, env.svc.DeleteAllFromCart(ctx, userID))

	items, err := env.svc.GetCart(ctx, userID)
	require.NoError(t, err)
	assert.Len(t, items, 0)
}
