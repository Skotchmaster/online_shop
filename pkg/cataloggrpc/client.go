package cataloggrpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn   *grpc.ClientConn
	client CatalogInternalClient
}

func NewClient(addr string) (*Client, error) {
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}

	return &Client{conn: conn, client: NewCatalogInternalClient(conn)}, nil
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) GetProductsByIDs(ctx context.Context, productIDs []string) (*GetProductsByIDsResponse, error) {
	return c.client.GetProductsByIDs(ctx, &GetProductsByIDsRequest{ProductIds: productIDs})
}

func (c *Client) DecrementStock(ctx context.Context, items []*StockItem) (*DecrementStockResponse, error) {
	return c.client.DecrementStock(ctx, &DecrementStockRequest{Items: items})
}

func (c *Client) IncrementStock(ctx context.Context, items []*StockItem) (*IncrementStockResponse, error) {
	return c.client.IncrementStock(ctx, &IncrementStockRequest{Items: items})
}
