package usecase_test

import (
	"context"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/fixture"
	"personal-finance/internal/usecase"

	"github.com/stretchr/testify/assert"
)

func TestMovement_UpdateWithoutDate(t *testing.T) {
	type (
		input struct {
			update func(uc *usecase.Movement) error
		}
		expected struct {
			err error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should return ErrDateRequired when updating one movement without date": {
			input: input{update: func(uc *usecase.Movement) error {
				_, err := uc.UpdateOne(context.Background(), fixture.MovementID, domain.Movement{Description: "Gym"})
				return err
			}},
			expected: expected{err: usecase.ErrDateRequired},
		},
		"should return ErrDateRequired when updating all next movements without date": {
			input: input{update: func(uc *usecase.Movement) error {
				_, err := uc.UpdateAllNext(context.Background(), fixture.MovementID, domain.Movement{Description: "Gym"})
				return err
			}},
			expected: expected{err: usecase.ErrDateRequired},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			uc := &usecase.Movement{}

			// Act
			err := tc.input.update(uc)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
		})
	}
}
