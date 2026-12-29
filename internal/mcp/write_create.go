package mcp

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

const (
	maxBatch        = 20
	minInstallments = 2
	maxInstallments = 24
)

type MovementInput struct {
	Description   string  `json:"description" jsonschema:"texto livre até 200 caracteres (dado do usuário)"`
	Amount        float64 `json:"amount" jsonschema:"valor positivo em BRL com até 2 casas; com installments é o total da compra; o sentido vem da categoria"`
	Date          string  `json:"date" jsonschema:"YYYY-MM-DD, fuso America/Sao_Paulo"`
	CategoryID    string  `json:"category_id" jsonschema:"UUID de list_categories"`
	SubcategoryID string  `json:"subcategory_id,omitempty" jsonschema:"UUID da subcategoria, que deve pertencer à categoria"`
	WalletID      string  `json:"wallet_id,omitempty" jsonschema:"UUID de list_wallets; sem wallet_id nem credit_card_id usa a carteira padrão"`
	CreditCardID  string  `json:"credit_card_id,omitempty" jsonschema:"UUID de list_credit_cards; nunca junto com wallet_id"`
	IsPaid        *bool   `json:"is_paid,omitempty" jsonschema:"padrão: true se a data é hoje ou passada, false se futura; no cartão é sempre false"`
	Installments  int     `json:"installments,omitempty" jsonschema:"2 a 24, só com credit_card_id; amount é o total"`
}

type PrepareMovementsIn struct {
	Movements []MovementInput `json:"movements" jsonschema:"1 a 20 movimentações, aplicadas juntas ou nenhuma"`
}

type movementArg struct {
	Description     string     `json:"description"`
	Amount          float64    `json:"amount"`
	Date            string     `json:"date"`
	CategoryID      uuid.UUID  `json:"category_id"`
	SubcategoryID   *uuid.UUID `json:"subcategory_id,omitempty"`
	WalletID        *uuid.UUID `json:"wallet_id,omitempty"`
	CreditCardID    *uuid.UUID `json:"credit_card_id,omitempty"`
	IsPaid          bool       `json:"is_paid"`
	Installments    int        `json:"installments,omitempty"`
	WalletDefaulted bool       `json:"wallet_defaulted,omitempty"`
}

type createArgs struct {
	Movements []movementArg `json:"movements"`
}

type movementSnap struct {
	ID                string  `json:"id"`
	Description       string  `json:"description"`
	Amount            float64 `json:"amount"`
	Date              string  `json:"date"`
	IsPaid            bool    `json:"is_paid"`
	WalletID          string  `json:"wallet_id,omitempty"`
	CreditCardID      string  `json:"credit_card_id,omitempty"`
	InvoiceID         string  `json:"invoice_id,omitempty"`
	CategoryID        string  `json:"category_id,omitempty"`
	SubcategoryID     string  `json:"subcategory_id,omitempty"`
	InstallmentNumber int     `json:"installment_number,omitempty"`
	TotalInstallments int     `json:"total_installments,omitempty"`
	UpdatedAt         string  `json:"updated_at"`
}

func snapOf(m domain.Movement) movementSnap {
	s := movementSnap{
		ID: idStr(m.ID), Description: m.Description, Amount: m.Amount.Float(), Date: dateStr(m.Date), IsPaid: m.IsPaid,
		WalletID: idStr(m.WalletID), CategoryID: idStr(m.CategoryID), SubcategoryID: idStr(m.SubCategoryID),
		UpdatedAt: m.DateUpdate.UTC().Format(time.RFC3339Nano),
	}
	if cc := m.CreditCardInfo; cc != nil {
		s.CreditCardID, s.InvoiceID = idStr(cc.CreditCardID), idStr(cc.InvoiceID)
		if cc.InstallmentNumber != nil {
			s.InstallmentNumber = *cc.InstallmentNumber
		}
		if cc.TotalInstallments != nil {
			s.TotalInstallments = *cc.TotalInstallments
		}
	}
	return s
}

func (e *writeEnv) normalizeCreate(ctx context.Context, in PrepareMovementsIn) (createArgs, error) {
	if len(in.Movements) < 1 || len(in.Movements) > maxBatch {
		return createArgs{}, invalidInput(fmt.Sprintf("movements deve ter de 1 a %d itens", maxBatch))
	}
	lk := e.lookups()
	out := createArgs{Movements: make([]movementArg, 0, len(in.Movements))}
	for i, m := range in.Movements {
		arg, err := e.normalizeMovement(ctx, lk, m)
		if err != nil {
			return createArgs{}, indexed("movements", i, err)
		}
		out.Movements = append(out.Movements, arg)
	}
	return out, nil
}

func (e *writeEnv) normalizeMovement(ctx context.Context, lk *lookups, m MovementInput) (movementArg, error) {
	desc := Sanitize(m.Description, MaxDescription)
	if desc == "" {
		return movementArg{}, invalidInput("description é obrigatória")
	}
	if err := checkAmount(m.Amount); err != nil {
		return movementArg{}, err
	}
	date, err := parseWriteDate("date", m.Date)
	if err != nil {
		return movementArg{}, err
	}
	catID, err := parseID("category_id", m.CategoryID)
	if err != nil {
		return movementArg{}, err
	}
	subID, err := parseOptionalID("subcategory_id", m.SubcategoryID)
	if err != nil {
		return movementArg{}, err
	}
	walletID, err := parseOptionalID("wallet_id", m.WalletID)
	if err != nil {
		return movementArg{}, err
	}
	cardID, err := parseOptionalID("credit_card_id", m.CreditCardID)
	if err != nil {
		return movementArg{}, err
	}
	if walletID != nil && cardID != nil {
		return movementArg{}, invalidInput("informe wallet_id ou credit_card_id, nunca os dois")
	}
	installments := m.Installments
	switch {
	case installments < 0 || installments > maxInstallments:
		return movementArg{}, invalidInput(fmt.Sprintf("installments deve estar entre %d e %d", minInstallments, maxInstallments))
	case installments == 1:
		installments = 0
	case installments >= minInstallments && cardID == nil:
		return movementArg{}, invalidInput("installments só vale com credit_card_id")
	}

	if _, err := lk.category(ctx, catID); err != nil {
		return movementArg{}, err
	}
	if subID != nil {
		ok, err := e.svc.SubCategories.IsSubCategoryBelongsToCategory(ctx, *subID, catID)
		if err != nil {
			return movementArg{}, e.fail(err)
		}
		if !ok {
			return movementArg{}, invalidInput("subcategory_id não pertence à category_id")
		}
	}

	arg := movementArg{
		Description: desc, Amount: m.Amount, Date: date.Format(dateLayout), CategoryID: catID, SubcategoryID: subID,
		Installments: installments,
	}
	switch {
	case cardID != nil:
		if _, err := lk.card(ctx, *cardID); err != nil {
			return movementArg{}, err
		}
		arg.CreditCardID = cardID
	case walletID != nil:
		if _, err := lk.wallet(ctx, *walletID); err != nil {
			return movementArg{}, err
		}
		arg.WalletID = walletID
	default:
		wallets, err := e.svc.Wallets.FindAll(ctx)
		if err != nil {
			return movementArg{}, e.fail(err)
		}
		if len(wallets) != 1 || wallets[0].ID == nil {
			return movementArg{}, invalidInput("não há carteira padrão: informe wallet_id ou credit_card_id")
		}
		arg.WalletID, arg.WalletDefaulted = wallets[0].ID, true
	}
	switch {
	case arg.CreditCardID != nil:
		arg.IsPaid = false
	case m.IsPaid != nil:
		arg.IsPaid = *m.IsPaid
	default:
		arg.IsPaid = arg.Date <= e.today()
	}
	return arg, nil
}

type createItem struct {
	arg       movementArg
	cat       domain.Category
	sub       string
	owner     string
	ownerName string
	per       money.Cents
	total     money.Cents
}

func (e *writeEnv) runCreate(ctx context.Context, a createArgs) (*outcome, error) {
	lk := e.lookups()
	tr := e.tracker(lk)
	items := make([]createItem, len(a.Movements))
	for i, arg := range a.Movements {
		cat, err := lk.category(ctx, arg.CategoryID)
		if err != nil {
			return nil, indexed("movements", i, err)
		}
		it := createItem{arg: arg, cat: cat, sub: lk.subcategoryName(ctx, arg.SubcategoryID), per: money.FromFloat(arg.Amount), total: money.FromFloat(arg.Amount)}
		if arg.Installments >= minInstallments {
			it.per = it.per.Div(arg.Installments)
			it.total = it.per * money.Cents(arg.Installments)
		}
		switch {
		case arg.CreditCardID != nil:
			card, err := lk.card(ctx, *arg.CreditCardID)
			if err != nil {
				return nil, indexed("movements", i, err)
			}
			it.ownerName = Sanitize(card.Name, MaxDescription)
			it.owner = "no cartão " + it.ownerName
			if err := tr.watchCard(ctx, *arg.CreditCardID); err != nil {
				return nil, indexed("movements", i, err)
			}
		default:
			w, err := lk.wallet(ctx, *arg.WalletID)
			if err != nil {
				return nil, indexed("movements", i, err)
			}
			it.ownerName = Sanitize(w.Description, MaxDescription)
			it.owner = "na carteira " + it.ownerName
			if err := tr.watchWallet(ctx, *arg.WalletID); err != nil {
				return nil, indexed("movements", i, err)
			}
		}
		items[i] = it
	}

	warnings, err := e.createWarnings(ctx, items)
	if err != nil {
		return nil, err
	}

	var created []domain.Movement
	var invoiceIDs []uuid.UUID
	for i, it := range items {
		mv, err := e.buildMovement(it)
		if err != nil {
			return nil, indexed("movements", i, err)
		}
		first, err := e.svc.Movement.Add(ctx, mv)
		if err != nil {
			return nil, indexed("movements", i, e.fail(err))
		}
		all := []domain.Movement{first}
		if it.arg.Installments >= minInstallments && first.CreditCardInfo != nil && first.CreditCardInfo.InstallmentGroupID != nil {
			list, err := e.svc.Movements.FindByInstallmentGroupFromNumber(ctx, *first.CreditCardInfo.InstallmentGroupID, 1)
			if err != nil {
				return nil, indexed("movements", i, e.fail(err))
			}
			all = list
		}
		for _, m := range all {
			created = append(created, m)
			if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
				invoiceIDs = append(invoiceIDs, *m.CreditCardInfo.InvoiceID)
			}
		}
	}

	effects, err := tr.effects(ctx, invoiceIDs)
	if err != nil {
		return nil, err
	}

	snaps := make([]movementSnap, len(created))
	ids := make([]uuid.UUID, 0, len(created))
	for i, m := range created {
		snaps[i] = snapOf(m)
		if m.ID != nil {
			ids = append(ids, *m.ID)
		}
	}
	return &outcome{
		Summary:   e.createSummary(items),
		Changes:   e.createChanges(items),
		Effects:   effects,
		Warnings:  warnings,
		After:     snaps,
		EntityIDs: ids,
		AppURL:    e.d.appURL("/dashboard"),
	}, nil
}

func (e *writeEnv) buildMovement(it createItem) (domain.Movement, error) {
	date, err := time.Parse(dateLayout, it.arg.Date)
	if err != nil {
		return domain.Movement{}, invalidInput("date deve ser YYYY-MM-DD")
	}
	amount := -it.per
	if it.cat.IsIncome {
		amount = it.per
	}
	catID := it.arg.CategoryID
	mv := domain.Movement{
		Description:   it.arg.Description,
		Amount:        amount,
		Date:          &date,
		IsPaid:        it.arg.IsPaid,
		CategoryID:    &catID,
		SubCategoryID: it.arg.SubcategoryID,
	}
	if it.arg.CreditCardID != nil {
		mv.TypePayment = domain.TypePaymentCreditCard
		mv.CreditCardInfo = &domain.CreditCardMovement{CreditCardID: it.arg.CreditCardID}
		if it.arg.Installments >= minInstallments {
			one, total := 1, it.arg.Installments
			mv.CreditCardInfo.InstallmentNumber, mv.CreditCardInfo.TotalInstallments = &one, &total
		}
		return mv, nil
	}
	mv.TypePayment = domain.TypePaymentDebit
	mv.WalletID = it.arg.WalletID
	return mv, nil
}

func (e *writeEnv) createWarnings(ctx context.Context, items []createItem) ([]string, error) {
	warnings := []string{}
	n := len(items)
	for i, it := range items {
		prefix := ""
		if n > 1 {
			prefix = fmt.Sprintf("Item %d: ", i+1)
		}
		if it.arg.WalletDefaulted {
			warnings = append(warnings, fmt.Sprintf("%sCarteira não informada: usei a carteira padrão (%s).", prefix, it.ownerName))
		}
		if it.arg.Installments >= minInstallments && it.total != money.FromFloat(it.arg.Amount) {
			warnings = append(warnings, fmt.Sprintf("%sO total foi ajustado de %s para %s para dividir em %d parcelas iguais de %s.",
				prefix, brl(it.arg.Amount), brl(it.total.Float()), it.arg.Installments, brl(it.per.Float())))
		}
		date, _ := time.Parse(dateLayout, it.arg.Date)
		rows, err := e.findDuplicates(ctx, it.per.Float(), date, it.arg.WalletID, it.arg.CreditCardID, false)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			warnings = append(warnings, duplicateWarning(prefix, rows, it.per.Float(), it.owner))
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if sameItem(items[i].arg, items[j].arg) {
				warnings = append(warnings, fmt.Sprintf("Os itens %d e %d parecem iguais (mesmo valor, mesma carteira ou cartão, data com até 1 dia de diferença).", i+1, j+1))
			}
		}
	}
	return warnings, nil
}

func sameItem(a, b movementArg) bool {
	if !samePrice(a.Amount, b.Amount) || !sameOwner(a, b) {
		return false
	}
	da, errA := time.Parse(dateLayout, a.Date)
	db, errB := time.Parse(dateLayout, b.Date)
	if errA != nil || errB != nil {
		return false
	}
	diff := da.Sub(db)
	return diff >= -24*time.Hour && diff <= 24*time.Hour
}

func sameOwner(a, b movementArg) bool {
	switch {
	case a.CreditCardID != nil && b.CreditCardID != nil:
		return *a.CreditCardID == *b.CreditCardID
	case a.WalletID != nil && b.WalletID != nil:
		return *a.WalletID == *b.WalletID
	}
	return false
}

func (e *writeEnv) itemText(it createItem) string {
	text := fmt.Sprintf("%s de %s \"%s\" (%s) em %s, %s",
		kindWord(it.cat.IsIncome), brl(it.total.Float()), it.arg.Description,
		categoryLabel(Sanitize(it.cat.Description, MaxDescription), it.sub), brDate(it.arg.Date), it.owner)
	if it.arg.Installments >= minInstallments {
		text += ", " + installmentText(it.arg.Installments, it.per.Float(), it.total.Float())
	}
	if it.arg.CreditCardID == nil {
		text += ", " + paidWord(it.arg.IsPaid)
	}
	return text
}

func (e *writeEnv) createSummary(items []createItem) string {
	if len(items) == 1 {
		return "Lançar " + e.itemText(items[0]) + "."
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = fmt.Sprintf("(%d) %s", i+1, e.itemText(it))
	}
	return fmt.Sprintf("Lançar %d movimentações: %s.", len(items), joinSentences(parts))
}

func (e *writeEnv) createChanges(items []createItem) []Change {
	out := []Change{}
	n := len(items)
	for i, it := range items {
		add := func(label, after string) { out = append(out, createdChange(itemPrefix(i, n, label), after)) }
		add("Tipo", kindLabel(it.cat.IsIncome))
		add("Descrição", it.arg.Description)
		add("Valor", brl(it.total.Float()))
		add("Data", brDate(it.arg.Date))
		add("Categoria", Sanitize(it.cat.Description, MaxDescription))
		if it.sub != "" {
			add("Subcategoria", it.sub)
		}
		if it.arg.CreditCardID != nil {
			add("Cartão", it.ownerName)
		} else {
			add("Carteira", it.ownerName)
			add("Situação", paidLabel(it.arg.IsPaid))
		}
		if it.arg.Installments >= minInstallments {
			add("Parcelas", installmentText(it.arg.Installments, it.per.Float(), it.total.Float()))
		}
	}
	return out
}
