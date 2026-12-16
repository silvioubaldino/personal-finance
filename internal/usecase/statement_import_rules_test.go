package usecase

import (
	"context"
	"testing"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStatementUseCase_SuggestCategoryFromHistory(t *testing.T) {
	catID, subID := uuid.New(), uuid.New()
	movRepo := new(MockStatementMovementRepository)
	movRepo.On("FindRecentCategorizedByNormalizedDescription", "padaria do ze").Return(catID, subID, nil)
	uc := newStatementUseCase(nil, nil, movRepo, nil)

	gotCat, gotSub, err := uc.SuggestCategoryFromHistory(authedCtx(), "  PADARIA do Ze! ")

	require.NoError(t, err)
	assert.Equal(t, catID, *gotCat)
	assert.Equal(t, subID, *gotSub)
	movRepo.AssertExpectations(t)
}

func TestStatementUseCase_ImportHashes(t *testing.T) {
	walletID := uuid.New()
	lines := []domain.ExtractedMovement{
		{Description: "CAFE", Amount: -5, Date: "2026-12-10"},
		{Description: "CAFE", Amount: -5, Date: "2026-12-10"},
		{Description: "UBER", Amount: -20, Date: "2026-12-11"},
	}
	first := domain.ComputeIdempotencyHashWithOrdinal("user-123", walletID.String(), mustParseDate("2026-12-10"), -5, "CAFE", 1)
	second := domain.ComputeIdempotencyHashWithOrdinal("user-123", walletID.String(), mustParseDate("2026-12-10"), -5, "CAFE", 2)

	tests := map[string]struct {
		ctx     context.Context
		wantErr error
	}{
		"hashes lines like the confirm and reports existing ones": {ctx: authedCtx()},
		"rejects a context without user":                          {ctx: context.Background(), wantErr: domain.ErrUnauthorized},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			movRepo := new(MockStatementMovementRepository)
			movRepo.On("FindExistingHashes", "user-123", mock.Anything).Return(map[string]bool{first: true}, nil)
			uc := newStatementUseCase(nil, nil, movRepo, nil)

			hashes, existing, err := uc.ImportHashes(tt.ctx, walletID.String(), lines)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, hashes, 3)
			assert.Equal(t, first, hashes[0])
			assert.Equal(t, second, hashes[1])
			assert.True(t, existing[hashes[0]])
			assert.False(t, existing[hashes[1]])
		})
	}
}

func TestStatementUseCase_Confirm_FlagsPlanLimit(t *testing.T) {
	walletID := uuid.New()
	movRepo := new(MockStatementMovementRepository)
	movRepo.On("FindExistingHashes", "user-123", mock.Anything).Return(map[string]bool{}, nil)
	movRepo.On("Add", (*gorm.DB)(nil), mock.Anything).Return(domain.Movement{}, nil).Once()
	limits := new(MockPlanLimitsValidator)
	limits.On("ValidateMovementCreation", mock.Anything).Return(nil).Once()
	limits.On("ValidateMovementCreation", mock.Anything).Return(ErrMovementLimitReached).Once()
	uc := NewStatementUseCase(nil, nil, movRepo, nil, limits, nil, nil, nil, nil, nil, nil)

	res, err := uc.Confirm(authedCtx(), domain.StatementConfirmInput{WalletID: walletID, Movements: []domain.ExtractedMovement{
		{Description: "A", Amount: -1, Date: "2026-12-10"},
		{Description: "B", Amount: -2, Date: "2026-12-10"},
	}})

	require.NoError(t, err)
	assert.True(t, res.LimitReached)
	assert.Equal(t, 1, res.Created)
	assert.Len(t, res.Errors, 1)
}
