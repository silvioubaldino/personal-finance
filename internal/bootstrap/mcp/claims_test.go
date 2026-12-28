package mcp

import (
	"context"

	"personal-finance/internal/infrastructure/gateway"
	"personal-finance/internal/plataform/authentication"
)

type stubClaims map[string]authentication.Plan

func (s stubClaims) GetUserClaims(_ context.Context, userID string) (gateway.UserClaims, error) {
	return gateway.UserClaims{Plan: s[userID]}, nil
}
