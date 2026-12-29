package output

import (
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type WalletOutput struct {
	ID                  *uuid.UUID  `json:"id,omitempty"`
	Description         string      `json:"description,omitempty"`
	Balance             money.Reais `json:"balance"`
	BalanceCents        money.Cents `json:"balance_cents"`
	InitialBalance      money.Reais `json:"initial_balance,omitempty"`
	InitialBalanceCents money.Cents `json:"initial_balance_cents,omitempty"`
	InitialDate         *time.Time  `json:"initial_date,omitempty"`
}

func ToWalletOutput(input domain.Wallet) WalletOutput {
	var truncated *time.Time
	if !input.InitialDate.IsZero() {
		t := input.InitialDate.Truncate(time.Second)
		truncated = &t
	}
	return WalletOutput{
		ID:                  input.ID,
		Description:         input.Description,
		Balance:             input.Balance.Reais(),
		BalanceCents:        input.Balance,
		InitialBalance:      input.InitialBalance.Reais(),
		InitialBalanceCents: input.InitialBalance,
		InitialDate:         truncated,
	}
}

type WalletOutputDTO struct {
	ID          *uuid.UUID `json:"id,omitempty"`
	Description string     `json:"description,omitempty"`
}

func ToWalletOutputDTO(input domain.Wallet) WalletOutputDTO {
	return WalletOutputDTO{
		ID:          input.ID,
		Description: input.Description,
	}
}
