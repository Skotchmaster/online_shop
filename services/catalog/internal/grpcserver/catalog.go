package grpcserver

import (
	"context"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/repo"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CatalogInternal struct {
	cataloggrpc.UnimplementedCatalogInternalServer
	Repo *repo.GormRepo
}

func (s *CatalogInternal) GetProductsByIDs(ctx context.Context, req *cataloggrpc.GetProductsByIDsRequest) (*cataloggrpc.GetProductsByIDsResponse, error) {
	if req == nil || len(req.ProductIds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "product_ids is required")
	}

	ids := make([]uuid.UUID, 0, len(req.ProductIds))
	for _, rawID := range req.ProductIds {
		parsed, err := uuid.Parse(rawID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid product id")
		}
		ids = append(ids, parsed)
	}

	items, err := s.Repo.GetProductsByIDs(ctx, ids)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to load products")
	}

	resp := &cataloggrpc.GetProductsByIDsResponse{Products: make([]*cataloggrpc.ProductInfo, 0, len(items))}
	for _, item := range items {
		resp.Products = append(resp.Products, &cataloggrpc.ProductInfo{
			ProductId: item.ID.String(),
			Price:     item.Price,
			Count:     uint32(item.Count),
		})
	}

	return resp, nil
}
