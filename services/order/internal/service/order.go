package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/Skotchmaster/online_shop/pkg/cataloggrpc"
	"github.com/Skotchmaster/online_shop/services/order/internal/models"
	"github.com/Skotchmaster/online_shop/services/order/internal/repo"
	"github.com/Skotchmaster/online_shop/services/order/internal/transport"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

var (
	ErrValidation = errors.New("validation") // 400
	ErrForbidden  = errors.New("forbidden")  // 403
	ErrNotFound   = errors.New("not found")  // 404
	ErrConflict   = errors.New("conflict")   // 409
	ErrInternal   = errors.New("internal")   // 500
)

func canTransition(from, to models.OrderStatus) bool {
	allowed := map[models.OrderStatus]map[models.OrderStatus]bool{
		models.OrderStatusNew: {
			models.OrderStatusPaid:      true,
			models.OrderStatusCancelled: true,
		},
		models.OrderStatusPaid: {
			models.OrderStatusShipped:   true,
			models.OrderStatusCancelled: true,
		},
		models.OrderStatusShipped: {
			models.OrderStatusDone: true,
		},
		models.OrderStatusDone:      {},
		models.OrderStatusCancelled: {},
	}
	return allowed[from][to]
}

type OrderService struct {
	Repo          OrderRepository
	CatalogClient CatalogProductReader
}

type OrderRepository interface {
	CreateOrder(ctx context.Context, order *models.Order) (*models.Order, error)
	ListOrders(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.Order, error)
	GetOrder(ctx context.Context, id uuid.UUID) (*models.Order, error)
	UpdateOrder(ctx context.Context, id uuid.UUID, prev models.OrderStatus, curr models.OrderStatus) (*models.Order, error)
	CancelOrder(ctx context.Context, id uuid.UUID, status models.OrderStatus) (*models.Order, error)
}

type CatalogProductReader interface {
	GetProductsByIDs(ctx context.Context, productIDs []string) (*cataloggrpc.GetProductsByIDsResponse, error)
	DecrementStock(ctx context.Context, items []*cataloggrpc.StockItem) (*cataloggrpc.DecrementStockResponse, error)
	IncrementStock(ctx context.Context, items []*cataloggrpc.StockItem) (*cataloggrpc.IncrementStockResponse, error)
}

func (svc *OrderService) CreateOrder(ctx context.Context, req transport.CreateOrderRequest, userID uuid.UUID) (*models.Order, error) {
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: items required", ErrValidation)
	}

	var total int64
	var items []models.OrderItem
	productIDs := make([]string, 0, len(req.Items))
	stockItems := make(map[uuid.UUID]uint32, len(req.Items))

	for i := range req.Items {
		if req.Items[i].ProductID == uuid.Nil {
			return nil, fmt.Errorf("%w: product_id required", ErrValidation)
		}
		if req.Items[i].Quantity <= 0 {
			return nil, fmt.Errorf("%w: quantity must be > 0", ErrValidation)
		}

		productIDs = append(productIDs, req.Items[i].ProductID.String())
		stockItems[req.Items[i].ProductID] += uint32(req.Items[i].Quantity)
	}

	if svc.CatalogClient == nil {
		return nil, fmt.Errorf("%w: catalog client not configured", ErrInternal)
	}

	productsResp, err := svc.CatalogClient.GetProductsByIDs(ctx, productIDs)
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return nil, fmt.Errorf("%w: invalid product ids", ErrValidation)
		}
		return nil, fmt.Errorf("%w: catalog lookup failed", ErrInternal)
	}

	type catalogProduct struct {
		price int64
		count uint32
	}

	productByID := make(map[uuid.UUID]catalogProduct, len(productsResp.Products))
	for _, product := range productsResp.Products {
		productID, parseErr := uuid.Parse(product.ProductId)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: catalog returned invalid product id", ErrInternal)
		}
		productByID[productID] = catalogProduct{price: product.Price, count: product.Count}
	}

	for i := range req.Items {
		product, ok := productByID[req.Items[i].ProductID]
		if !ok {
			return nil, fmt.Errorf("%w: product not found", ErrValidation)
		}
		if req.Items[i].Quantity > int(product.count) {
			return nil, fmt.Errorf("%w: insufficient stock", ErrConflict)
		}

		lineTotal := int64(req.Items[i].Quantity) * product.price

		item := models.OrderItem{
			ProductID: req.Items[i].ProductID,
			Quantity:  req.Items[i].Quantity,
			UnitPrice: product.price,
			LineTotal: lineTotal,
		}

		total += lineTotal
		items = append(items, item)
	}

	decrementItems := make([]*cataloggrpc.StockItem, 0, len(stockItems))
	for productID, qty := range stockItems {
		decrementItems = append(decrementItems, &cataloggrpc.StockItem{
			ProductId: productID.String(),
			Quantity:  qty,
		})
	}

	if _, err := svc.CatalogClient.DecrementStock(ctx, decrementItems); err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			return nil, fmt.Errorf("%w: insufficient stock", ErrConflict)
		}
		if status.Code(err) == codes.InvalidArgument {
			return nil, fmt.Errorf("%w: invalid product ids", ErrValidation)
		}
		return nil, fmt.Errorf("%w: stock decrement failed", ErrInternal)
	}

	order := &models.Order{
		UserID: userID,
		Status: models.OrderStatusNew,
		Total:  total,
		Items:  items,
	}

	created, err := svc.Repo.CreateOrder(ctx, order)
	if err != nil {
		if _, restoreErr := svc.CatalogClient.IncrementStock(ctx, decrementItems); restoreErr != nil {
			return nil, fmt.Errorf("%w: order create failed and stock restore failed", ErrInternal)
		}
		return nil, err
	}

	return created, nil
}

func (svc *OrderService) ListOrders(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.Order, error) {
	return svc.Repo.ListOrders(ctx, userID, limit, offset)
}

func (svc *OrderService) GetOrder(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*models.Order, error) {
	order, err := svc.Repo.GetOrder(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if order.UserID != userID {
		return nil, ErrNotFound
	}
	return order, nil
}

func (svc *OrderService) UpdateOrder(ctx context.Context, id uuid.UUID, status models.OrderStatus) (*models.Order, error) {
	order, err := svc.Repo.GetOrder(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	prev := order.Status

	if !canTransition(prev, status) {
		return nil, ErrConflict
	}

	updated, err := svc.Repo.UpdateOrder(ctx, id, prev, status)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		} else {
			if errors.Is(err, repo.ErrOrderStatusConflict) {
				return nil, ErrConflict
			}
		}
		return nil, err
	}

	return updated, nil
}

func (svc *OrderService) CancelOrder(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*models.Order, error) {
	order, err := svc.Repo.GetOrder(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if order.UserID != userID {
		return nil, ErrForbidden
	}

	status := order.Status

	if status != models.OrderStatusNew {
		return nil, ErrConflict
	}

	updated, err := svc.Repo.CancelOrder(ctx, id, models.OrderStatusNew)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	restoreItems := make([]*cataloggrpc.StockItem, 0, len(updated.Items))
	for _, item := range updated.Items {
		restoreItems = append(restoreItems, &cataloggrpc.StockItem{
			ProductId: item.ProductID.String(),
			Quantity:  uint32(item.Quantity),
		})
	}

	if _, err := svc.CatalogClient.IncrementStock(ctx, restoreItems); err != nil {
		return nil, fmt.Errorf("%w: order cancelled but stock restore failed", ErrInternal)
	}

	return updated, err
}
