package grpcserver

import (
	"context"
	"errors"

	"github.com/Skotchmaster/online_shop/pkg/authgrpc"
	"github.com/Skotchmaster/online_shop/services/auth/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthInternal struct {
	authgrpc.UnimplementedAuthInternalServer
	Svc *service.AuthService
}

func (s *AuthInternal) RefreshTokens(ctx context.Context, req *authgrpc.RefreshTokensRequest) (*authgrpc.RefreshTokensResponse, error) {
	if req == nil || req.RefreshToken == "" {
		return nil, status.Error(codes.Unauthenticated, "missing refresh token")
	}

	res, err := s.Svc.Refresh(ctx, req.RefreshToken)
	if err != nil {
		if errors.Is(err, service.ErrInvalidRefreshToken) {
			return nil, status.Error(codes.Unauthenticated, "invalid refresh token")
		}
		return nil, status.Error(codes.Internal, "refresh failed")
	}

	return &authgrpc.RefreshTokensResponse{
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
		AccessExp:    res.AccessExp.Unix(),
		RefreshExp:   res.RefreshExp.Unix(),
		IsAdmin:      res.IsAdmin,
	}, nil
}
