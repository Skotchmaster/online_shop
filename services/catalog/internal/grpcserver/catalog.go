package grpcserver

import (
	"context"
	"errors"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/catalog/internal/repo"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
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

func (s *CatalogInternal) DecrementStock(ctx context.Context, req *cataloggrpc.DecrementStockRequest) (*cataloggrpc.DecrementStockResponse, error) {
	if req == nil || len(req.Items) == 0 {
		return nil, status.Error(codes.InvalidArgument, "items is required")
	}

	items := make(map[uuid.UUID]uint, len(req.Items))
	for _, item := range req.Items {
		if item == nil || item.ProductId == "" || item.Quantity == 0 {
			return nil, status.Error(codes.InvalidArgument, "product_id and quantity are required")
		}

		productID, err := uuid.Parse(item.ProductId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid product id")
		}

		items[productID] += uint(item.Quantity)
	}

	if err := s.Repo.DecrementStock(ctx, items); err != nil {
		if errors.Is(err, repo.ErrInsufficientStock) {
			return nil, status.Error(codes.FailedPrecondition, "insufficient stock")
		}
		return nil, status.Error(codes.Internal, "failed to decrement stock")
	}

	return &cataloggrpc.DecrementStockResponse{}, nil
}

func (s *CatalogInternal) IncrementStock(ctx context.Context, req *cataloggrpc.IncrementStockRequest) (*cataloggrpc.IncrementStockResponse, error) {
	if req == nil || len(req.Items) == 0 {
		return nil, status.Error(codes.InvalidArgument, "items is required")
	}

	items := make(map[uuid.UUID]uint, len(req.Items))
	for _, item := range req.Items {
		if item == nil || item.ProductId == "" || item.Quantity == 0 {
			return nil, status.Error(codes.InvalidArgument, "product_id and quantity are required")
		}

		productID, err := uuid.Parse(item.ProductId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid product id")
		}

		items[productID] += uint(item.Quantity)
	}

	if err := s.Repo.IncrementStock(ctx, items); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "product not found")
		}
		return nil, status.Error(codes.Internal, "failed to increment stock")
	}

	return &cataloggrpc.IncrementStockResponse{}, nil
}
