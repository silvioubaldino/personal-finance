package output

import (
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type CreditCardOutput struct {
	ID               *uuid.UUID   `json:"id,omitempty"`
	Name             string       `json:"name"`
	CreditLimit      money.Reais  `json:"credit_limit"`
	CreditLimitCents money.Cents  `json:"credit_limit_cents"`
	ClosingDay       int          `json:"closing_day"`
	DueDay           int          `json:"due_day"`
	Color            string       `json:"color,omitempty"`
	DefaultWallet    WalletOutput `json:"default_wallet,omitempty"`
	DateUpdate       time.Time    `json:"date_update"`
}

func ToCreditCardOutput(input domain.CreditCard) CreditCardOutput {
	return CreditCardOutput{
		ID:               input.ID,
		Name:             input.Name,
		CreditLimit:      input.CreditLimit.Reais(),
		CreditLimitCents: input.CreditLimit,
		ClosingDay:       input.ClosingDay,
		DueDay:           input.DueDay,
		Color:            input.Color,
		DefaultWallet:    ToWalletOutput(input.DefaultWallet),
		DateUpdate:       input.DateUpdate,
	}
}

type CreditCardOutputDTO struct {
	ID   *uuid.UUID `json:"id,omitempty"`
	Name string     `json:"name"`
}

func ToCreditCardOutputDTO(input domain.CreditCard) CreditCardOutputDTO {
	return CreditCardOutputDTO{
		ID:   input.ID,
		Name: input.Name,
	}
}

type CreditCardWithOpenInvoicesOutput struct {
	CreditCardOutput
	OpenInvoices []InvoiceOutput `json:"open_invoices"`
}

func ToCreditCardWithOpenInvoicesOutput(input domain.CreditCardWithOpenInvoices) CreditCardWithOpenInvoicesOutput {
	openInvoices := make([]InvoiceOutput, len(input.OpenInvoices))
	for i, invoice := range input.OpenInvoices {
		openInvoices[i] = ToInvoiceOutput(invoice)
	}

	return CreditCardWithOpenInvoicesOutput{
		CreditCardOutput: ToCreditCardOutput(input.CreditCard),
		OpenInvoices:     openInvoices,
	}
}
