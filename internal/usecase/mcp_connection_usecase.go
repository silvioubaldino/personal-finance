package usecase

import (
	"context"
	"fmt"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/push"
	"personal-finance/pkg/log"

	"github.com/google/uuid"
)

const (
	mcpConnectionPushTitle = "Nova IA conectada"
	mcpConnectionPushBody  = "%s foi conectada ao seu Personal Finance. Não foi você? Toque para desconectar."
	mcpConnectionPushType  = "mcp_connection_created"
)

type McpConnectionPushSender interface {
	SendWithData(ctx context.Context, tokens []string, title, body string, data any) (push.SendResult, error)
}

type McpConnectionDeviceRepository interface {
	FindByUserIDs(ctx context.Context, userIDs []string) ([]domain.Device, error)
	DeleteByTokens(ctx context.Context, tokens []string) error
}

type McpConnection struct {
	deviceRepo McpConnectionDeviceRepository
	pushSender McpConnectionPushSender
}

func NewMcpConnection(deviceRepo McpConnectionDeviceRepository, pushSender McpConnectionPushSender) McpConnection {
	return McpConnection{deviceRepo: deviceRepo, pushSender: pushSender}
}

func (u McpConnection) ConnectionCreated(ctx context.Context, userID, clientName string, connectionID uuid.UUID) error {
	devices, err := u.deviceRepo.FindByUserIDs(ctx, []string{userID})
	if err != nil {
		return fmt.Errorf("finding devices: %w", err)
	}
	if len(devices) == 0 {
		return nil
	}

	tokens := make([]string, len(devices))
	for i, d := range devices {
		tokens[i] = d.ExpoPushToken
	}

	body := fmt.Sprintf(mcpConnectionPushBody, clientName)
	data := map[string]string{"type": mcpConnectionPushType, "connection_id": connectionID.String()}
	result, err := u.pushSender.SendWithData(ctx, tokens, mcpConnectionPushTitle, body, data)
	if err != nil {
		return fmt.Errorf("sending push: %w", err)
	}

	if len(result.InvalidTokens) > 0 {
		if err := u.deviceRepo.DeleteByTokens(ctx, result.InvalidTokens); err != nil {
			log.ErrorContext(ctx, "mcp connection push: cleaning invalid tokens", log.Err(err))
		}
	}
	return nil
}
