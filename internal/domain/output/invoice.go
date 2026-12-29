package output

import (
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type InvoiceOutput struct {
	ID          *uuid.UUID          `json:"id,omitempty"`
	Name        string              `json:"name"`
	CreditCard  CreditCardOutputDTO `json:"credit_card"`
	PeriodStart time.Time           `json:"period_start"`
	PeriodEnd   time.Time           `json:"period_end"`
	DueDate     time.Time           `json:"due_date"`
	PaymentDate *time.Time          `json:"payment_date,omitempty"`
	Amount      money.Reais         `json:"amount"`
	AmountCents money.Cents         `json:"amount_cents"`
	IsPaid      bool                `json:"is_paid"`
	Wallet      WalletOutputDTO     `json:"wallet,omitempty"`
	DateUpdate  time.Time           `json:"date_update"`

	AdvancePaidAmount      money.Reais `json:"advance_paid_amount"`
	AdvancePaidAmountCents money.Cents `json:"advance_paid_amount_cents"`
	RemainingAmount        money.Reais `json:"remaining_amount"`
	RemainingAmountCents   money.Cents `json:"remaining_amount_cents"`
}

type AdvancePaymentOutput struct {
	ID          uuid.UUID   `json:"id"`
	PaymentDate string      `json:"payment_date"`
	Amount      money.Reais `json:"amount"`
	AmountCents money.Cents `json:"amount_cents"`
	WalletID    *uuid.UUID  `json:"wallet_id,omitempty"`
	Description string      `json:"description"`
}

func ToAdvancePaymentsOutput(payments []domain.InvoiceAdvancePayment) []AdvancePaymentOutput {
	result := make([]AdvancePaymentOutput, len(payments))
	for i, payment := range payments {
		result[i] = AdvancePaymentOutput{
			ID:          payment.ID,
			PaymentDate: payment.PaymentDate.Format("2006-01-02"),
			Amount:      payment.Amount.Reais(),
			AmountCents: payment.Amount,
			WalletID:    payment.WalletID,
			Description: payment.Description,
		}
	}
	return result
}

type InvoiceWithAdvancePaymentsOutput struct {
	InvoiceOutput
	AdvancePayments []AdvancePaymentOutput `json:"advance_payments"`
}

func ToInvoiceWithAdvancePaymentsOutput(input domain.Invoice) InvoiceWithAdvancePaymentsOutput {
	return InvoiceWithAdvancePaymentsOutput{
		InvoiceOutput:   ToInvoiceOutput(input),
		AdvancePayments: ToAdvancePaymentsOutput(input.AdvancePayments),
	}
}

func ToInvoiceOutput(input domain.Invoice) InvoiceOutput {
	return InvoiceOutput{
		ID:          input.ID,
		Name:        input.DueDate.Month().String(),
		CreditCard:  ToCreditCardOutputDTO(input.CreditCard),
		PeriodStart: input.PeriodStart,
		PeriodEnd:   input.PeriodEnd,
		DueDate:     input.DueDate,
		PaymentDate: input.PaymentDate,
		Amount:      input.Amount.Reais(),
		AmountCents: input.Amount,
		IsPaid:      input.IsPaid,
		Wallet:      ToWalletOutputDTO(input.Wallet),
		DateUpdate:  input.DateUpdate,

		AdvancePaidAmount:      input.AdvancePaidAmount.Reais(),
		AdvancePaidAmountCents: input.AdvancePaidAmount,
		RemainingAmount:        input.RemainingAmount.Reais(),
		RemainingAmountCents:   input.RemainingAmount,
	}
}

type DetailedInvoiceOutput struct {
	InvoiceOutput
	AdvancePayments []AdvancePaymentOutput `json:"advance_payments"`
	Movements       MovementListOutput     `json:"movements"`
}

func ToDetailedInvoiceOutput(input domain.DetailedInvoice) DetailedInvoiceOutput {
	return DetailedInvoiceOutput{
		InvoiceOutput:   ToInvoiceOutput(input.Invoice),
		AdvancePayments: ToAdvancePaymentsOutput(input.AdvancePayments),
		Movements:       ToMovementListOutput(input.Movements),
	}
}
