package domain

import (
	"personal-finance/internal/domain/money"
	"testing"
)

func TestCreditCard_HasSufficientLimit(t *testing.T) {
	tests := []struct {
		name        string
		creditLimit money.Cents
		amount      money.Cents
		want        bool
	}{
		{
			name:        "limite suficiente para despesa",
			creditLimit: 500000,
			amount:      -100000,
			want:        true,
		},
		{
			name:        "limite insuficiente para despesa",
			creditLimit: 50000,
			amount:      -100000,
			want:        false,
		},
		{
			name:        "limite exato para despesa",
			creditLimit: 100000,
			amount:      -100000,
			want:        true,
		},
		{
			name:        "limite zero com despesa",
			creditLimit: 0.0,
			amount:      -10000,
			want:        false,
		},
		{
			name:        "limite zero sem movimentação",
			creditLimit: 0.0,
			amount:      0.0,
			want:        true,
		},
		{
			name:        "aumentando limite (reversão de despesa)",
			creditLimit: 100000,
			amount:      50000,
			want:        true,
		},
		{
			name:        "limite negativo com nova despesa",
			creditLimit: -10000,
			amount:      -5000,
			want:        false,
		},
		{
			name:        "limite negativo com reversão suficiente",
			creditLimit: -10000,
			amount:      20000,
			want:        true,
		},
		{
			name:        "limite negativo com crédito que não zera o limite",
			creditLimit: -10000,
			amount:      5000,
			want:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := CreditCard{
				CreditLimit: tt.creditLimit,
			}
			if got := c.HasSufficientLimit(tt.amount); got != tt.want {
				t.Errorf("CreditCard.HasSufficientLimit() = %v, want %v", got, tt.want)
			}
		})
	}
}
