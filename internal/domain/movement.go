package domain

import (
	"encoding/json"
	"personal-finance/internal/domain/money"
	"time"

	"github.com/google/uuid"
)

type (
	Movement struct {
		ID              *uuid.UUID          `json:"id,omitempty" gorm:"primaryKey"`
		Description     string              `json:"description,omitempty"`
		Amount          money.Cents         `json:"amount"`
		Date            *time.Time          `json:"date"`
		UserID          string              `json:"user_id"`
		IsPaid          bool                `json:"is_paid"`
		IsRecurrent     bool                `json:"is_recurrent"`
		RecurrentID     *uuid.UUID          `json:"recurrent_id"`
		PairID          *uuid.UUID          `json:"pair_id,omitempty"`
		CreditCardInfo  *CreditCardMovement `json:"credit_card_info,omitempty"`
		WalletID        *uuid.UUID          `json:"wallet_id,omitempty"`
		Wallet          Wallet              `json:"wallets,omitempty"`
		TypePayment     TypePayment         `json:"type_payment,omitempty"`
		CategoryID      *uuid.UUID          `json:"category_id,omitempty"`
		Category        Category            `json:"categories,omitempty"`
		SubCategoryID   *uuid.UUID          `json:"sub_category_id,omitempty"`
		SubCategory     SubCategory         `json:"sub_categories,omitempty"`
		IdempotencyHash *string             `json:"idempotency_hash,omitempty"`
		DateCreate      time.Time           `json:"date_create"`
		DateUpdate      time.Time           `json:"date_update"`
	}

	CreditCardMovement struct {
		InvoiceID          *uuid.UUID `json:"invoice_id,omitempty"`
		CreditCardID       *uuid.UUID `json:"credit_card_id,omitempty"`
		InstallmentGroupID *uuid.UUID `json:"installment_group_id,omitempty"`
		InstallmentNumber  *int       `json:"installment_number,omitempty"`
		TotalInstallments  *int       `json:"total_installments,omitempty"`
	}

	MovementList []Movement

	PeriodData struct {
		Movements MovementList
		Invoices  []DetailedInvoice
	}
)

func (m Movement) ShouldCreateRecurrent() bool {
	return m.IsRecurrent && m.RecurrentID == nil
}

func (ml MovementList) GetPaidMovements() MovementList {
	var paidList MovementList
	for _, movement := range ml {
		if movement.IsPaid {
			paidList = append(paidList, movement)
		}
	}
	return paidList
}

func (ml MovementList) GetExpenseMovements() MovementList {
	var expenseList MovementList
	for _, movement := range ml {
		if movement.Amount < 0 {
			expenseList = append(expenseList, movement)
		}
	}
	return expenseList
}

func (ml MovementList) GetIncomeMovements() MovementList {
	var incomeList MovementList
	for _, movement := range ml {
		if movement.Amount > 0 {
			incomeList = append(incomeList, movement)
		}
	}
	return incomeList
}

// GetOperationalMovements excludes internal transfers between the user's own wallets:
// they move money without representing real income/expense.
func (ml MovementList) GetOperationalMovements() MovementList {
	var operational MovementList
	for _, movement := range ml {
		if movement.TypePayment == TypePaymentInternalTransfer {
			continue
		}
		operational = append(operational, movement)
	}
	return operational
}

func (ml MovementList) GetSumByCategory() map[uuid.UUID]money.Cents {
	m := make(map[uuid.UUID]money.Cents)
	for _, movement := range ml {
		if movement.CategoryID == nil {
			continue
		}
		m[*movement.CategoryID] += movement.Amount
	}
	return m
}

func (m Movement) ReverseAmount() money.Cents {
	return -m.Amount
}

func (m Movement) IsCreditCardMovement() bool {
	return m.TypePayment == TypePaymentCreditCard
}

func (m Movement) IsInstallmentMovement() bool {
	return m.CreditCardInfo != nil &&
		m.CreditCardInfo.InstallmentNumber != nil &&
		m.CreditCardInfo.TotalInstallments != nil
}

func (m Movement) BuildInstallmentMovement(installmentNumber int, date time.Time) Movement {
	id := uuid.New()
	return Movement{
		ID:          &id,
		Description: m.Description,
		Amount:      m.Amount,
		Date:        &date,
		UserID:      m.UserID,
		IsPaid:      m.IsPaid,
		IsRecurrent: m.IsRecurrent,
		CreditCardInfo: &CreditCardMovement{
			CreditCardID:       m.CreditCardInfo.CreditCardID,
			InstallmentGroupID: m.CreditCardInfo.InstallmentGroupID,
			InstallmentNumber:  &installmentNumber,
			TotalInstallments:  m.CreditCardInfo.TotalInstallments,
		},
		WalletID:      m.WalletID,
		TypePayment:   m.TypePayment,
		CategoryID:    m.CategoryID,
		SubCategoryID: m.SubCategoryID,
	}
}

func (m Movement) GenerateInstallmentMovements() MovementList {
	if !m.IsInstallmentMovement() {
		return MovementList{}
	}

	remainingInstallments := *m.CreditCardInfo.TotalInstallments - *m.CreditCardInfo.InstallmentNumber
	if remainingInstallments < 0 {
		return MovementList{}
	}

	groupID := uuid.New()

	m.CreditCardInfo.InstallmentGroupID = &groupID
	movements := MovementList{m}

	installment := *m.CreditCardInfo.InstallmentNumber
	for i := 0; i < remainingInstallments; i++ {
		installmentDate := m.Date.AddDate(0, i+1, 0)
		installment++
		movements = append(movements, m.BuildInstallmentMovement(installment, installmentDate))
	}

	return movements
}

func (v Movement) MarshalJSON() ([]byte, error) {
	type alias Movement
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

func (v *Movement) UnmarshalJSON(data []byte) error {
	type alias Movement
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
