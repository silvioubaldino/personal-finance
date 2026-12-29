package usecase

import (
	"context"
	"testing"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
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
		{Description: "CAFE", Amount: -500, Date: "2026-12-10"},
		{Description: "CAFE", Amount: -500, Date: "2026-12-10"},
		{Description: "UBER", Amount: -2000, Date: "2026-12-11"},
	}
	first := domain.ComputeIdempotencyHashWithOrdinal("user-123", walletID.String(), mustParseDate("2026-12-10"), -500, "CAFE", 1)
	second := domain.ComputeIdempotencyHashWithOrdinal("user-123", walletID.String(), mustParseDate("2026-12-10"), -500, "CAFE", 2)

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

type capLimits struct{ max int64 }

func (capLimits) MovementUsageLimited(context.Context) (bool, error) { return true, nil }

func (c capLimits) CheckMovementUsage(used int64) error {
	if used >= c.max {
		return ErrMovementLimitReached
	}
	return nil
}

func TestStatementUseCase_Confirm_FlagsPlanLimit(t *testing.T) {
	store := &fakeImportStore{count: 49}
	uc := newConfirmUseCase(store, nil, capLimits{max: 50})
	today := time.Now().Format(time.DateOnly)

	res, err := uc.Confirm(authedCtx(), domain.StatementConfirmInput{WalletID: uuid.New(), Movements: []domain.ExtractedMovement{
		{Description: "A", Amount: -100, Date: today},
		{Description: "B", Amount: -200, Date: today},
		{Description: "C", Amount: -300, Date: today},
	}})

	require.NoError(t, err)
	assert.True(t, res.LimitReached)
	assert.Equal(t, 1, res.Created)
	assert.Len(t, res.Errors, 1)
	assert.Len(t, store.movements, 1)
}
