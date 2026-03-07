package tests

import (
	"context"
	"os"
	"testing"

	"github.com/Skotchmaster/online_shop/services/catalog/internal/models"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/repo"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/service"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type integrationEnv struct {
	db  *gorm.DB
	svc *service.CatalogService
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	dsn := os.Getenv("CATALOG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CATALOG_TEST_DATABASE_URL is required for tests")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Product{}))

	env := &integrationEnv{
		db:  db,
		svc: &service.CatalogService{Repo: &repo.GormRepo{DB: db}},
	}

	t.Cleanup(func() {
		truncateTables(t, db)
	})

	return env
}

func truncateTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	err := db.Exec("TRUNCATE TABLE products RESTART IDENTITY CASCADE").Error
	require.NoError(t, err)
}

func TestCatalogService_CreateAndGetProduct(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()

	created, err := env.svc.CreateProduct(ctx, transport.CreateProductRequest{
		Name:        "Phone",
		Description: "Smartphone",
		Price:       100,
		Count:       2,
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	got, err := env.svc.GetProduct(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, created.ID, got.ID)
	assert.Equal(t, "Phone", got.Name)
}

func TestCatalogService_PatchAndDeleteProduct(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()

	created, err := env.svc.CreateProduct(ctx, transport.CreateProductRequest{
		Name:        "Old Name",
		Description: "Old Desc",
		Price:       100,
		Count:       2,
	})
	require.NoError(t, err)

	name := "New Name"
	price := int64(250)
	count := uint(5)

	updated, err := env.svc.PatchProduct(ctx, transport.PatchProductRequest{
		Name:  &name,
		Price: &price,
		Count: &count,
	}, created.ID)
	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, "New Name", updated.Name)
	assert.Equal(t, int64(250), updated.Price)
	assert.Equal(t, uint(5), updated.Count)

	require.NoError(t, env.svc.DeleteProduct(ctx, created.ID))

	deleted, err := env.svc.GetProduct(ctx, created.ID)
	require.Error(t, err)
	assert.Nil(t, deleted)
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestCatalogService_GetProducts_WithPagination(t *testing.T) {
	env := newIntegrationEnv(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		_, err := env.svc.CreateProduct(ctx, transport.CreateProductRequest{
			Name:        "Product " + uuid.NewString(),
			Description: "Description",
			Price:       int64(10 + i),
			Count:       uint(i + 1),
		})
		require.NoError(t, err)
	}

	total, items, err := env.svc.GetProducts(ctx, 0, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	require.NotNil(t, items)
	assert.Len(t, *items, 2)
}
