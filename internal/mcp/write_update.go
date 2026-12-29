package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type PrepareMovementUpdateIn struct {
	MovementID    string   `json:"movement_id" jsonschema:"UUID da movimentação (list_movements/get_movement)"`
	Description   string   `json:"description,omitempty" jsonschema:"novo texto, até 200 caracteres (dado do usuário)"`
	Amount        *float64 `json:"amount,omitempty" jsonschema:"novo valor positivo em BRL; em item do cartão mantém o sentido (compra ou estorno); nos demais, o sentido vem da categoria"`
	Date          string   `json:"date,omitempty" jsonschema:"nova data YYYY-MM-DD"`
	CategoryID    string   `json:"category_id,omitempty" jsonschema:"nova categoria; em item do cartão, só categoria de despesa"`
	SubcategoryID string   `json:"subcategory_id,omitempty"`
	WalletID      string   `json:"wallet_id,omitempty" jsonschema:"nova carteira; não vale para compra no cartão"`
	IsPaid        *bool    `json:"is_paid,omitempty" jsonschema:"só altere se o usuário pediu exatamente isso; não vale para compra no cartão"`
}

type updateArgs struct {
	MovementID    uuid.UUID  `json:"movement_id"`
	Description   *string    `json:"description,omitempty"`
	Amount        *float64   `json:"amount,omitempty"`
	Date          *string    `json:"date,omitempty"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty"`
	SubcategoryID *uuid.UUID `json:"subcategory_id,omitempty"`
	WalletID      *uuid.UUID `json:"wallet_id,omitempty"`
	IsPaid        *bool      `json:"is_paid,omitempty"`
}

func guardEditable(m domain.Movement) error {
	switch {
	case m.TypePayment == domain.TypePaymentInternalTransfer:
		return invalidInput("transferências não podem ser editadas por aqui; use o app")
	case m.TypePayment.IsInvoicePayment() || m.TypePayment == domain.TypePaymentInvoiceRemainder:
		return invalidInput("pagamentos e adiantamentos de fatura não podem ser editados por aqui; use o app")
	}
	return nil
}

func recategorizedIsIncome(existing domain.Movement, cat domain.Category) (bool, error) {
	if !existing.IsCreditCardMovement() {
		return cat.IsIncome, nil
	}
	if cat.IsIncome && !sameID(existing.CategoryID, cat.ID) {
		return false, invalidInput("no cartão, category_id deve ser de despesa, também em estorno")
	}
	return movementIsIncome(existing), nil
}

func updateKind(m domain.Movement) string {
	if m.IsCreditCardMovement() && movementIsIncome(m) {
		return "crédito no cartão"
	}
	return kindWord(movementIsIncome(m))
}

func (e *writeEnv) normalizeUpdate(ctx context.Context, in PrepareMovementUpdateIn) (updateArgs, error) {
	id, err := parseID("movement_id", in.MovementID)
	if err != nil {
		return updateArgs{}, err
	}
	existing, err := e.svc.Movements.FindByID(ctx, id)
	if err != nil {
		return updateArgs{}, e.fail(err)
	}
	if err := guardEditable(existing); err != nil {
		return updateArgs{}, err
	}
	lk := e.lookups()
	a := updateArgs{MovementID: id}
	if in.Description != "" {
		desc := Sanitize(in.Description, MaxDescription)
		if desc == "" {
			return updateArgs{}, invalidInput("description não pode ficar vazia")
		}
		a.Description = &desc
	}
	if in.Amount != nil {
		if err := checkAmount(*in.Amount); err != nil {
			return updateArgs{}, err
		}
		a.Amount = in.Amount
	}
	if in.Date != "" {
		d, err := parseWriteDate("date", in.Date)
		if err != nil {
			return updateArgs{}, err
		}
		ds := d.Format(dateLayout)
		a.Date = &ds
	}
	if a.CategoryID, err = parseOptionalID("category_id", in.CategoryID); err != nil {
		return updateArgs{}, err
	}
	if a.SubcategoryID, err = parseOptionalID("subcategory_id", in.SubcategoryID); err != nil {
		return updateArgs{}, err
	}
	if a.WalletID, err = parseOptionalID("wallet_id", in.WalletID); err != nil {
		return updateArgs{}, err
	}
	a.IsPaid = in.IsPaid

	if existing.IsCreditCardMovement() && (a.WalletID != nil || a.IsPaid != nil) {
		return updateArgs{}, invalidInput("compras no cartão não aceitam wallet_id nem is_paid")
	}
	if a.CategoryID != nil {
		if _, err := lk.category(ctx, *a.CategoryID); err != nil {
			return updateArgs{}, err
		}
	}
	if a.SubcategoryID != nil {
		catID := existing.CategoryID
		if a.CategoryID != nil {
			catID = a.CategoryID
		}
		if catID == nil {
			return updateArgs{}, invalidInput("subcategory_id exige uma categoria")
		}
		ok, err := e.svc.SubCategories.IsSubCategoryBelongsToCategory(ctx, *a.SubcategoryID, *catID)
		if err != nil {
			return updateArgs{}, e.fail(err)
		}
		if !ok {
			return updateArgs{}, invalidInput("subcategory_id não pertence à categoria")
		}
	}
	if a.WalletID != nil {
		if _, err := lk.wallet(ctx, *a.WalletID); err != nil {
			return updateArgs{}, err
		}
	}
	if a.Description == nil && a.Amount == nil && a.Date == nil && a.CategoryID == nil &&
		a.SubcategoryID == nil && a.WalletID == nil && a.IsPaid == nil {
		return updateArgs{}, invalidInput("informe ao menos um campo para alterar")
	}
	return a, nil
}

func (e *writeEnv) runUpdate(ctx context.Context, a updateArgs, before *movementSnap) (*outcome, error) {
	confirming := before != nil
	if confirming {
		if err := e.lockRow(ctx, "movements", a.MovementID); err != nil {
			return nil, e.fail(err)
		}
	}
	existing, err := e.svc.Movements.FindByID(ctx, a.MovementID)
	if err != nil {
		if confirming {
			return nil, &ToolError{Code: "conflict", Message: "a movimentação mudou ou foi removida desde a prévia; faça uma nova prévia"}
		}
		return nil, e.fail(err)
	}
	if err := guardEditable(existing); err != nil {
		return nil, err
	}
	snap := snapOf(existing)
	if confirming {
		prev, err := time.Parse(time.RFC3339Nano, before.UpdatedAt)
		if err != nil || !existing.DateUpdate.Equal(prev) {
			return nil, &ToolError{Code: "conflict", Message: "a movimentação mudou desde a prévia; faça uma nova prévia"}
		}
	}

	lk := e.lookups()
	tr := e.tracker(lk)
	next := existing
	next.Wallet, next.Category, next.SubCategory = domain.Wallet{}, domain.Category{}, domain.SubCategory{}
	if existing.CreditCardInfo != nil {
		c := *existing.CreditCardInfo
		next.CreditCardInfo = &c
	}

	isIncome := movementIsIncome(existing)
	if a.CategoryID != nil {
		cat, err := lk.category(ctx, *a.CategoryID)
		if err != nil {
			return nil, err
		}
		if isIncome, err = recategorizedIsIncome(existing, cat); err != nil {
			return nil, err
		}
		next.CategoryID = a.CategoryID
		if a.SubcategoryID == nil && !sameID(existing.CategoryID, a.CategoryID) {
			next.SubCategoryID = nil
		}
	}
	if a.SubcategoryID != nil {
		next.SubCategoryID = a.SubcategoryID
	}
	oldAbs := existing.Amount.Abs().Float()
	newAbs := oldAbs
	if a.Amount != nil {
		newAbs = *a.Amount
	}
	next.Amount = money.FromFloat(newAbs)
	if !isIncome {
		next.Amount = -next.Amount
	}
	if a.Description != nil {
		next.Description = *a.Description
	}
	if a.Date != nil {
		d, err := time.Parse(dateLayout, *a.Date)
		if err != nil {
			return nil, invalidInput("date deve ser YYYY-MM-DD")
		}
		next.Date = &d
	}
	if a.WalletID != nil {
		next.WalletID = a.WalletID
	}

	changes := []Change{}
	oldDesc := Sanitize(existing.Description, MaxDescription)
	if next.Description != existing.Description {
		changes = append(changes, newChange("Descrição", oldDesc, next.Description))
	}
	if !samePrice(newAbs, oldAbs) {
		changes = append(changes, newChange("Valor", brl(oldAbs), brl(newAbs)))
	}
	if dateStr(next.Date) != dateStr(existing.Date) {
		changes = append(changes, newChange("Data", brDate(dateStr(existing.Date)), brDate(dateStr(next.Date))))
	}
	if !sameID(next.CategoryID, existing.CategoryID) {
		changes = append(changes, newChange("Categoria", lk.categoryName(ctx, existing.CategoryID), lk.categoryName(ctx, next.CategoryID)))
	}
	if !sameID(next.SubCategoryID, existing.SubCategoryID) {
		ch := Change{Label: "Subcategoria"}
		if old := lk.subcategoryName(ctx, existing.SubCategoryID); old != "" {
			ch.Before = strp(old)
		}
		if nw := lk.subcategoryName(ctx, next.SubCategoryID); nw != "" {
			ch.After = strp(nw)
		}
		changes = append(changes, ch)
	}
	if !existing.IsCreditCardMovement() && !sameID(next.WalletID, existing.WalletID) {
		changes = append(changes, newChange("Carteira", lk.walletName(ctx, existing.WalletID), lk.walletName(ctx, next.WalletID)))
	}
	paidChanged := a.IsPaid != nil && *a.IsPaid != existing.IsPaid
	if paidChanged {
		changes = append(changes, newChange("Situação", paidLabel(existing.IsPaid), paidLabel(*a.IsPaid)))
	}
	if len(changes) == 0 {
		return nil, invalidInput("nenhuma alteração: os valores informados já são os atuais")
	}

	var cardID *uuid.UUID
	if existing.CreditCardInfo != nil {
		cardID = existing.CreditCardInfo.CreditCardID
	}
	if cardID != nil {
		if err := tr.watchCard(ctx, *cardID); err != nil {
			return nil, err
		}
	} else {
		for _, w := range []*uuid.UUID{existing.WalletID, next.WalletID} {
			if w != nil {
				if err := tr.watchWallet(ctx, *w); err != nil {
					return nil, err
				}
			}
		}
	}

	if _, err := e.svc.Movement.UpdateOne(ctx, a.MovementID, next); err != nil {
		return nil, e.fail(err)
	}
	if paidChanged {
		var err error
		if *a.IsPaid {
			_, err = e.svc.Movement.Pay(ctx, a.MovementID, *next.Date)
		} else {
			_, err = e.svc.Movement.RevertPay(ctx, a.MovementID)
		}
		if err != nil {
			return nil, e.fail(err)
		}
	}
	updated, err := e.svc.Movements.FindByID(ctx, a.MovementID)
	if err != nil {
		return nil, e.fail(err)
	}

	var invoiceIDs []uuid.UUID
	for _, m := range []domain.Movement{existing, updated} {
		if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
			invoiceIDs = append(invoiceIDs, *m.CreditCardInfo.InvoiceID)
		}
	}
	effects, err := tr.effects(ctx, invoiceIDs)
	if err != nil {
		return nil, err
	}

	summary := fmt.Sprintf("Alterar %s \"%s\" de %s em %s: %s.",
		updateKind(existing), oldDesc, brl(oldAbs), brDate(dateStr(existing.Date)), describeChanges(changes))
	return &outcome{
		Summary:   summary,
		Changes:   changes,
		Effects:   effects,
		Warnings:  []string{},
		Before:    snap,
		After:     snapOf(updated),
		EntityIDs: []uuid.UUID{a.MovementID},
		AppURL:    e.d.appURL("/dashboard"),
	}, nil
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func describeChanges(changes []Change) string {
	parts := make([]string, len(changes))
	for i, c := range changes {
		before, after := "vazio", "vazio"
		if c.Before != nil {
			before = *c.Before
		}
		if c.After != nil {
			after = *c.After
		}
		parts[i] = fmt.Sprintf("%s de \"%s\" para \"%s\"", c.Label, before, after)
	}
	return joinSentences(parts)
}

func decodeSnap(raw *string) (*movementSnap, error) {
	if raw == nil {
		return nil, nil
	}
	var s movementSnap
	if err := json.Unmarshal([]byte(*raw), &s); err != nil {
		return nil, err
	}
	return &s, nil
}
