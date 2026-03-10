package authgrpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn   *grpc.ClientConn
	client AuthInternalClient
}

func NewClient(addr string) (*Client, error) {
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}

	return &Client{conn: conn, client: NewAuthInternalClient(conn)}, nil
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) RefreshTokens(ctx context.Context, refreshToken, accessToken string) (*RefreshTokensResponse, error) {
	return c.client.RefreshTokens(ctx, &RefreshTokensRequest{
		RefreshToken: refreshToken,
		AccessToken:  accessToken,
	})
}
