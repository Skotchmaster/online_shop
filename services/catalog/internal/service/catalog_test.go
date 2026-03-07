package service

import (
	"context"
	"testing"

	"github.com/Skotchmaster/online_shop/services/catalog/internal/repo"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/transport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCatalogService() *CatalogService {
	return &CatalogService{Repo: &repo.GormRepo{}}
}

func TestCatalogService_CreateProduct_Validation(t *testing.T) {
	t.Parallel()

	svc := newTestCatalogService()
	ctx := context.Background()

	tests := []struct {
		name string
		req  transport.CreateProductRequest
	}{
		{
			name: "empty name",
			req:  transport.CreateProductRequest{Name: "", Description: "desc", Price: 10, Count: 1},
		},
		{
			name: "empty description",
			req:  transport.CreateProductRequest{Name: "name", Description: "", Price: 10, Count: 1},
		},
		{
			name: "negative price",
			req:  transport.CreateProductRequest{Name: "name", Description: "desc", Price: -1, Count: 1},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			prod, err := svc.CreateProduct(ctx, tt.req)
			require.Error(t, err)
			assert.Nil(t, prod)
			assert.ErrorIs(t, err, ErrValidation)
		})
	}
}

func TestCatalogService_PatchProduct_Validation(t *testing.T) {
	t.Parallel()

	svc := newTestCatalogService()
	ctx := context.Background()

	empty := ""
	price := int64(-1)

	tests := []struct {
		name string
		req  transport.PatchProductRequest
	}{
		{
			name: "negative price",
			req:  transport.PatchProductRequest{Price: &price},
		},
		{
			name: "empty name",
			req:  transport.PatchProductRequest{Name: &empty},
		},
		{
			name: "empty description",
			req:  transport.PatchProductRequest{Description: &empty},
		},
		{
			name: "empty patch",
			req:  transport.PatchProductRequest{},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			prod, err := svc.PatchProduct(ctx, tt.req, uuid.New())
			require.Error(t, err)
			assert.Nil(t, prod)
			assert.ErrorIs(t, err, ErrValidation)
		})
	}
}

func TestCatalogService_SearchProducts_EmptyQuery_ReturnsEmpty(t *testing.T) {
	t.Parallel()

	svc := newTestCatalogService()

	total, items, err := svc.SearchProducts(context.Background(), "   ", -10, -5)
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
	require.NotNil(t, items)
	assert.Len(t, *items, 0)
}
