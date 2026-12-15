package usecase

import (
	"context"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/push"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type MockMcpConnectionPushSender struct {
	mock.Mock
}

func (m *MockMcpConnectionPushSender) SendWithData(_ context.Context, tokens []string, title, body string, data any) (push.SendResult, error) {
	args := m.Called(tokens, title, body, data)
	return args.Get(0).(push.SendResult), args.Error(1)
}

func TestMcpConnection_ConnectionCreated(t *testing.T) {
	type (
		input struct {
			userID       string
			clientName   string
			connectionID uuid.UUID
		}
		expected struct {
			err error
		}
	)

	var (
		connectionID = uuid.MustParse("9c1f3a52-7d0e-4e0f-9a55-5d3a3c8b1e11")
		body         = "Claude foi conectada ao seu Personal Finance. Não foi você? Toque para desconectar."
		data         = map[string]string{"type": "mcp_connection_created", "connection_id": connectionID.String()}
		devices      = []domain.Device{{ExpoPushToken: "ExponentPushToken[a]"}, {ExpoPushToken: "ExponentPushToken[b]"}}
		tokens       = []string{"ExponentPushToken[a]", "ExponentPushToken[b]"}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(devRepo *MockPushDeviceRepository, sender *MockMcpConnectionPushSender)
		// expected
		expected expected
	}{
		"should send the push to every device of the user": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, sender *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return(devices, nil)
				sender.On("SendWithData", tokens, "Nova IA conectada", body, data).Return(push.SendResult{SuccessCount: 2}, nil)
			},
			expected: expected{err: nil},
		},
		"should do nothing when the user has no device": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, _ *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return([]domain.Device{}, nil)
			},
			expected: expected{err: nil},
		},
		"should delete the tokens expo reports as invalid": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, sender *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return(devices, nil)
				sender.On("SendWithData", tokens, "Nova IA conectada", body, data).
					Return(push.SendResult{SuccessCount: 1, FailureCount: 1, InvalidTokens: []string{"ExponentPushToken[b]"}}, nil)
				devRepo.On("DeleteByTokens", []string{"ExponentPushToken[b]"}).Return(nil)
			},
			expected: expected{err: nil},
		},
		"should not fail when deleting invalid tokens fails": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, sender *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return(devices, nil)
				sender.On("SendWithData", tokens, "Nova IA conectada", body, data).
					Return(push.SendResult{InvalidTokens: []string{"ExponentPushToken[b]"}}, nil)
				devRepo.On("DeleteByTokens", []string{"ExponentPushToken[b]"}).Return(assert.AnError)
			},
			expected: expected{err: nil},
		},
		"should return error when finding devices fails": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, _ *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return([]domain.Device{}, assert.AnError)
			},
			expected: expected{err: assert.AnError},
		},
		"should return error when sending the push fails": {
			input: input{userID: "u1", clientName: "Claude", connectionID: connectionID},
			mockSetup: func(devRepo *MockPushDeviceRepository, sender *MockMcpConnectionPushSender) {
				devRepo.On("FindByUserIDs", []string{"u1"}).Return(devices, nil)
				sender.On("SendWithData", tokens, "Nova IA conectada", body, data).Return(push.SendResult{}, assert.AnError)
			},
			expected: expected{err: assert.AnError},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				devRepo = &MockPushDeviceRepository{}
				sender  = &MockMcpConnectionPushSender{}
				svc     = NewMcpConnection(devRepo, sender)
			)
			defer devRepo.AssertExpectations(t)
			defer sender.AssertExpectations(t)
			tc.mockSetup(devRepo, sender)

			// Act
			err := svc.ConnectionCreated(context.Background(), tc.input.userID, tc.input.clientName, tc.input.connectionID)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
		})
	}
}
