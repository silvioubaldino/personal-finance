package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type DetailedInvoice struct {
	Invoice
	Movements MovementList `json:"movements"`
}

type Invoice struct {
	ID           *uuid.UUID  `json:"id,omitempty" gorm:"primaryKey"`
	CreditCardID *uuid.UUID  `json:"credit_card_id"`
	CreditCard   CreditCard  `json:"credit_card"`
	PeriodStart  time.Time   `json:"period_start"`
	PeriodEnd    time.Time   `json:"period_end"`
	DueDate      time.Time   `json:"due_date"`
	PaymentDate  *time.Time  `json:"payment_date,omitempty"`
	Amount       money.Cents `json:"amount"`
	IsPaid       bool        `json:"is_paid"`
	WalletID     *uuid.UUID  `json:"wallet_id,omitempty"`
	Wallet       Wallet      `json:"wallets,omitempty"`
	UserID       string      `json:"user_id"`
	DateCreate   time.Time   `json:"date_create"`
	DateUpdate   time.Time   `json:"date_update"`

	AdvancePaidAmount money.Cents             `json:"advance_paid_amount" gorm:"-"`
	RemainingAmount   money.Cents             `json:"remaining_amount" gorm:"-"`
	AdvancePayments   []InvoiceAdvancePayment `json:"advance_payments,omitempty" gorm:"-"`
}

type InvoiceAdvancePayment struct {
	ID          uuid.UUID   `json:"id"`
	PaymentDate time.Time   `json:"payment_date"`
	Amount      money.Cents `json:"amount"`
	WalletID    *uuid.UUID  `json:"wallet_id,omitempty"`
	Description string      `json:"description"`
}

func NewInvoiceAdvancePayments(movements MovementList) []InvoiceAdvancePayment {
	result := make([]InvoiceAdvancePayment, 0, len(movements))
	for _, movement := range movements {
		if movement.ID == nil || movement.TypePayment != TypePaymentInvoiceAdvancePayment {
			continue
		}
		payment := InvoiceAdvancePayment{
			ID:          *movement.ID,
			Amount:      movement.Amount,
			WalletID:    movement.WalletID,
			Description: movement.Description,
		}
		if movement.Date != nil {
			payment.PaymentDate = *movement.Date
		}
		result = append(result, payment)
	}
	return result
}

func (i Invoice) WithAdvancePayments(payments []InvoiceAdvancePayment) Invoice {
	var advance money.Cents
	for _, payment := range payments {
		advance += payment.Amount
	}
	i.AdvancePayments = payments
	i.AdvancePaidAmount = advance
	i.RemainingAmount = i.Amount - advance
	return i
}

func calculateInvoicePeriod(creditCardClosingDay int, date time.Time) (time.Time, time.Time) {
	year := date.Year()
	month := date.Month()

	periodStart := time.Date(year, month, creditCardClosingDay+1, 0, 0, 0, 0, date.Location())
	if date.Day() <= creditCardClosingDay {
		periodStart = periodStart.AddDate(0, -1, 0)
	}

	periodEnd := periodStart.AddDate(0, 1, 0).AddDate(0, 0, -1)

	return periodStart, periodEnd
}

func calculateDueDate(creditCardDueDay int, periodEnd time.Time) time.Time {
	dueMonth := periodEnd.Month()
	dueYear := periodEnd.Year()

	if periodEnd.Day() >= creditCardDueDay {
		dueMonth = dueMonth + 1
		if dueMonth > 12 {
			dueMonth = 1
			dueYear = dueYear + 1
		}
	}

	dueDate := time.Date(dueYear, dueMonth, creditCardDueDay, 0, 0, 0, 0, periodEnd.Location())

	return dueDate
}

func BuildInvoice(creditCard CreditCard, movementDate time.Time) Invoice {
	periodStart, periodEnd := calculateInvoicePeriod(creditCard.ClosingDay, movementDate)
	dueDate := calculateDueDate(creditCard.DueDay, periodEnd)

	return Invoice{
		CreditCardID: creditCard.ID,
		PeriodStart:  periodStart,
		PeriodEnd:    periodEnd,
		DueDate:      dueDate,
		Amount:       0,
		IsPaid:       false,
		WalletID:     creditCard.DefaultWalletID,
	}
}

func (v Invoice) MarshalJSON() ([]byte, error) {
	type alias Invoice
	return json.Marshal(struct {
		alias
		Amount                 money.Reais `json:"amount"`
		AmountCents            money.Cents `json:"amount_cents"`
		AdvancePaidAmount      money.Reais `json:"advance_paid_amount"`
		AdvancePaidAmountCents money.Cents `json:"advance_paid_amount_cents"`
		RemainingAmount        money.Reais `json:"remaining_amount"`
		RemainingAmountCents   money.Cents `json:"remaining_amount_cents"`
	}{
		alias:                  alias(v),
		Amount:                 v.Amount.Reais(),
		AmountCents:            v.Amount,
		AdvancePaidAmount:      v.AdvancePaidAmount.Reais(),
		AdvancePaidAmountCents: v.AdvancePaidAmount,
		RemainingAmount:        v.RemainingAmount.Reais(),
		RemainingAmountCents:   v.RemainingAmount,
	})
}

func (v *Invoice) UnmarshalJSON(data []byte) error {
	type alias Invoice
	aux := struct {
		*alias
		Amount                 *money.Reais `json:"amount"`
		AmountCents            *money.Cents `json:"amount_cents"`
		AdvancePaidAmount      *money.Reais `json:"advance_paid_amount"`
		AdvancePaidAmountCents *money.Cents `json:"advance_paid_amount_cents"`
		RemainingAmount        *money.Reais `json:"remaining_amount"`
		RemainingAmountCents   *money.Cents `json:"remaining_amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	if err := money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents); err != nil {
		return err
	}
	if err := money.Assign(&v.AdvancePaidAmount, "advance_paid_amount", aux.AdvancePaidAmount, aux.AdvancePaidAmountCents); err != nil {
		return err
	}
	return money.Assign(&v.RemainingAmount, "remaining_amount", aux.RemainingAmount, aux.RemainingAmountCents)
}

func (v InvoiceAdvancePayment) MarshalJSON() ([]byte, error) {
	type alias InvoiceAdvancePayment
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *InvoiceAdvancePayment) UnmarshalJSON(data []byte) error {
	type alias InvoiceAdvancePayment
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v DetailedInvoice) MarshalJSON() ([]byte, error) {
	type alias Invoice
	return json.Marshal(struct {
		alias
		Amount                 money.Reais  `json:"amount"`
		AmountCents            money.Cents  `json:"amount_cents"`
		AdvancePaidAmount      money.Reais  `json:"advance_paid_amount"`
		AdvancePaidAmountCents money.Cents  `json:"advance_paid_amount_cents"`
		RemainingAmount        money.Reais  `json:"remaining_amount"`
		RemainingAmountCents   money.Cents  `json:"remaining_amount_cents"`
		Movements              MovementList `json:"movements"`
	}{
		alias:                  alias(v.Invoice),
		Amount:                 v.Amount.Reais(),
		AmountCents:            v.Amount,
		AdvancePaidAmount:      v.AdvancePaidAmount.Reais(),
		AdvancePaidAmountCents: v.AdvancePaidAmount,
		RemainingAmount:        v.RemainingAmount.Reais(),
		RemainingAmountCents:   v.RemainingAmount,
		Movements:              v.Movements,
	})
}

func (v *DetailedInvoice) UnmarshalJSON(data []byte) error {
	var aux struct {
		Movements MovementList `json:"movements"`
	}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	v.Movements = aux.Movements
	return v.Invoice.UnmarshalJSON(data)
}
