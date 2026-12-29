package mcp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"personal-finance/internal/domain/money"
	"sort"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type (
	MovementWriter interface {
		Add(ctx context.Context, movement domain.Movement) (domain.Movement, error)
		UpdateOne(ctx context.Context, id uuid.UUID, movement domain.Movement) (domain.Movement, error)
		Pay(ctx context.Context, id uuid.UUID, date time.Time) (domain.Movement, error)
		RevertPay(ctx context.Context, id uuid.UUID) (domain.Movement, error)
	}
	TransferWriter interface {
		Execute(ctx context.Context, input usecase.TransferInput) (usecase.TransferOutput, error)
	}
	EstimateWriter interface {
		FindByMonth(ctx context.Context, month int, year int) ([]domain.EstimateCategories, error)
		AddEstimateCategory(ctx context.Context, category domain.EstimateCategories) (domain.EstimateCategories, error)
		AddEstimateSubCategory(ctx context.Context, subEstimate domain.EstimateSubCategories) (domain.EstimateSubCategories, error)
		UpdateEstimateCategoryAmount(ctx context.Context, id *uuid.UUID, amount money.Cents) (domain.EstimateCategories, error)
		UpdateEstimateSubCategoryAmount(ctx context.Context, id *uuid.UUID, amount money.Cents) (domain.EstimateSubCategories, error)
	}
	WalletFinder interface {
		FindAll(ctx context.Context) ([]domain.Wallet, error)
		FindByID(ctx context.Context, id *uuid.UUID) (domain.Wallet, error)
	}
	CategoryFinder interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.Category, error)
	}
	SubCategoryFinder interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.SubCategory, error)
		IsSubCategoryBelongsToCategory(ctx context.Context, subCategoryID uuid.UUID, categoryID uuid.UUID) (bool, error)
	}
	CreditCardFinder interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.CreditCard, error)
	}
	InvoiceFinder interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error)
		FindOpenByCreditCard(ctx context.Context, creditCardID uuid.UUID) ([]domain.Invoice, error)
	}
	MovementFinder interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.Movement, error)
		FindByInstallmentGroupFromNumber(ctx context.Context, groupID uuid.UUID, fromNumber int) (domain.MovementList, error)
	}
	StatementImporter interface {
		ApplyImportRules(ctx context.Context, result *domain.StatementExtractResult, creditCardID *uuid.UUID)
		SuggestCategoryFromHistory(ctx context.Context, description string) (*uuid.UUID, *uuid.UUID, error)
		LockImport(ctx context.Context, kind domain.ImportKind, accountID uuid.UUID) error
		ImportHashes(ctx context.Context, scopeKey string, movements []domain.ExtractedMovement) ([]string, map[string]bool, error)
		Confirm(ctx context.Context, input domain.StatementConfirmInput) (domain.StatementConfirmResult, error)
		ConfirmInvoice(ctx context.Context, input domain.InvoiceConfirmInput) (domain.StatementConfirmResult, error)
	}
)

type WriteServices struct {
	Tx            *gorm.DB
	Movement      MovementWriter
	Transfer      TransferWriter
	Estimate      EstimateWriter
	Wallets       WalletFinder
	Categories    CategoryFinder
	SubCategories SubCategoryFinder
	CreditCards   CreditCardFinder
	Invoices      InvoiceFinder
	Movements     MovementFinder
	Import        StatementImporter
}

type outcome struct {
	Summary   string
	Changes   []Change
	Effects   []Change
	Warnings  []string
	Before    any
	After     any
	EntityIDs []uuid.UUID
	AppURL    string
}

type writeEnv struct {
	d      Deps
	svc    WriteServices
	userID string
	now    time.Time
}

func (e *writeEnv) today() string { return e.now.Format(dateLayout) }

func (e *writeEnv) fail(err error) error { return e.d.mapWriteErr(err) }

func (d Deps) mapWriteErr(err error) error {
	var te *ToolError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &te):
		return err
	case errors.Is(err, usecase.ErrWalletLimitReached):
		return limitReached("limite de carteiras do plano free atingido")
	case errors.Is(err, usecase.ErrCreditCardLimitReached):
		return limitReached("limite de cartões do plano free atingido")
	case errors.Is(err, usecase.ErrMovementLimitReached):
		return limitReached("limite de movimentações do mês no plano free atingido")
	case errors.Is(err, usecase.ErrRecurrenceLimitReached):
		return limitReached("limite de recorrências do mês no plano free atingido")
	case errors.Is(err, usecase.ErrInsufficientBalance), errors.Is(err, domain.ErrWalletInsufficient):
		return invalidInput("saldo insuficiente na carteira")
	case errors.Is(err, domain.ErrCreditLimitInsufficient):
		return invalidInput("limite disponível do cartão insuficiente")
	case errors.Is(err, usecase.ErrCreditCardNoDefaultWallet), errors.Is(err, usecase.ErrInvoiceWithoutWallet):
		return invalidInput("o cartão não tem carteira padrão; ajuste no app")
	case errors.Is(err, usecase.ErrTransferMustUsePairEndpoint):
		return invalidInput("transferências só podem ser alteradas no app")
	case errors.Is(err, usecase.ErrMovementAlreadyPaid):
		return invalidInput("a movimentação já está paga")
	case errors.Is(err, usecase.ErrMovementNotPaid):
		return invalidInput("a movimentação já está pendente")
	case errors.Is(err, usecase.ErrCreditMovementShouldNotBePaid), errors.Is(err, usecase.ErrCreditCardPay):
		return invalidInput("compras no cartão ficam pendentes até o pagamento da fatura")
	case errors.Is(err, usecase.ErrSameWalletTransfer):
		return invalidInput("as carteiras de origem e destino devem ser diferentes")
	case errors.Is(err, usecase.ErrImportInProgress):
		return &ToolError{Code: "conflict", Message: "outro import desta conta ainda está em andamento; aguarde alguns segundos e prepare de novo"}
	case errors.Is(err, usecase.ErrInvoiceAlreadyPaid):
		return invalidInput("a fatura já está paga; importe no app")
	case errors.Is(err, domain.ErrConflict):
		return invalidInput("a operação conflita com o estado atual (por exemplo, compra de fatura já paga); ajuste no app")
	default:
		return mapErr(err)
	}
}

func limitReached(msg string) error {
	return &ToolError{Code: "limit_reached", Message: msg}
}

func indexed(field string, i int, err error) error {
	var te *ToolError
	if errors.As(err, &te) {
		c := *te
		c.Message = fmt.Sprintf("%s[%d]: %s", field, i, te.Message)
		return &c
	}
	return err
}

func checkAmount(v float64) error {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0) || v <= 0:
		return invalidInput("amount deve ser positivo")
	case !isCents(v):
		return invalidInput("amount deve ter no máximo 2 casas decimais")
	case v > 999999999.99:
		return invalidInput("amount acima do máximo permitido")
	}
	return nil
}

func parseWriteDate(field, s string) (time.Time, error) {
	t, err := parseDate(field, s)
	if err != nil {
		return time.Time{}, err
	}
	if t.Year() < 2000 || t.Year() > 2100 {
		return time.Time{}, invalidInput(field + " fora do intervalo permitido")
	}
	return t, nil
}

type lookups struct {
	e       *writeEnv
	cats    map[uuid.UUID]domain.Category
	subs    map[uuid.UUID]domain.SubCategory
	wallets map[uuid.UUID]domain.Wallet
	cards   map[uuid.UUID]domain.CreditCard
}

func (e *writeEnv) lookups() *lookups {
	return &lookups{
		e: e, cats: map[uuid.UUID]domain.Category{}, subs: map[uuid.UUID]domain.SubCategory{},
		wallets: map[uuid.UUID]domain.Wallet{}, cards: map[uuid.UUID]domain.CreditCard{},
	}
}

func (l *lookups) category(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	if c, ok := l.cats[id]; ok {
		return c, nil
	}
	c, err := l.e.svc.Categories.FindByID(ctx, id)
	if err != nil {
		return domain.Category{}, l.e.fail(err)
	}
	l.cats[id] = c
	return c, nil
}

func (l *lookups) subcategory(ctx context.Context, id uuid.UUID) (domain.SubCategory, error) {
	if s, ok := l.subs[id]; ok {
		return s, nil
	}
	s, err := l.e.svc.SubCategories.FindByID(ctx, id)
	if err != nil {
		return domain.SubCategory{}, l.e.fail(err)
	}
	l.subs[id] = s
	return s, nil
}

func (l *lookups) wallet(ctx context.Context, id uuid.UUID) (domain.Wallet, error) {
	if w, ok := l.wallets[id]; ok {
		return w, nil
	}
	w, err := l.e.svc.Wallets.FindByID(ctx, &id)
	if err != nil {
		return domain.Wallet{}, l.e.fail(err)
	}
	l.wallets[id] = w
	return w, nil
}

func (l *lookups) card(ctx context.Context, id uuid.UUID) (domain.CreditCard, error) {
	if c, ok := l.cards[id]; ok {
		return c, nil
	}
	c, err := l.e.svc.CreditCards.FindByID(ctx, id)
	if err != nil {
		return domain.CreditCard{}, l.e.fail(err)
	}
	l.cards[id] = c
	return c, nil
}

func (l *lookups) categoryName(ctx context.Context, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	c, err := l.category(ctx, *id)
	if err != nil {
		return ""
	}
	return Sanitize(c.Description, MaxDescription)
}

func (l *lookups) subcategoryName(ctx context.Context, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	s, err := l.subcategory(ctx, *id)
	if err != nil {
		return ""
	}
	return Sanitize(s.Description, MaxDescription)
}

func (l *lookups) walletName(ctx context.Context, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	w, err := l.wallet(ctx, *id)
	if err != nil {
		return ""
	}
	return Sanitize(w.Description, MaxDescription)
}

type trackedWallet struct {
	name   string
	before money.Cents
}

type trackedCard struct {
	name   string
	before money.Cents
}

type effectTracker struct {
	e        *writeEnv
	lk       *lookups
	wallets  map[uuid.UUID]trackedWallet
	cards    map[uuid.UUID]trackedCard
	invoices map[uuid.UUID]money.Cents
}

func (e *writeEnv) tracker(lk *lookups) *effectTracker {
	return &effectTracker{
		e: e, lk: lk, wallets: map[uuid.UUID]trackedWallet{}, cards: map[uuid.UUID]trackedCard{},
		invoices: map[uuid.UUID]money.Cents{},
	}
}

func (t *effectTracker) watchWallet(ctx context.Context, id uuid.UUID) error {
	if _, ok := t.wallets[id]; ok {
		return nil
	}
	w, err := t.e.svc.Wallets.FindByID(ctx, &id)
	if err != nil {
		return t.e.fail(err)
	}
	t.wallets[id] = trackedWallet{name: Sanitize(w.Description, MaxDescription), before: w.Balance}
	return nil
}

func (t *effectTracker) watchCard(ctx context.Context, id uuid.UUID) error {
	if _, ok := t.cards[id]; ok {
		return nil
	}
	c, err := t.e.svc.CreditCards.FindByID(ctx, id)
	if err != nil {
		return t.e.fail(err)
	}
	t.cards[id] = trackedCard{name: Sanitize(c.Name, MaxDescription), before: c.CreditLimit}
	open, err := t.e.svc.Invoices.FindOpenByCreditCard(ctx, id)
	if err != nil {
		return t.e.fail(err)
	}
	for _, inv := range open {
		if inv.ID != nil {
			t.invoices[*inv.ID] = inv.Amount.Abs()
		}
	}
	return nil
}

func (t *effectTracker) effects(ctx context.Context, invoiceIDs []uuid.UUID) ([]Change, error) {
	var out []Change

	walletIDs := make([]uuid.UUID, 0, len(t.wallets))
	for id := range t.wallets {
		walletIDs = append(walletIDs, id)
	}
	sort.Slice(walletIDs, func(i, j int) bool { return t.wallets[walletIDs[i]].name < t.wallets[walletIDs[j]].name })
	for _, id := range walletIDs {
		w, err := t.e.svc.Wallets.FindByID(ctx, &id)
		if err != nil {
			return nil, t.e.fail(err)
		}
		before := t.wallets[id]
		if before.before != w.Balance {
			out = append(out, newChange("Saldo da carteira "+before.name, brl(before.before.Float()), brl(w.Balance.Float())))
		}
	}

	cardIDs := make([]uuid.UUID, 0, len(t.cards))
	for id := range t.cards {
		cardIDs = append(cardIDs, id)
	}
	sort.Slice(cardIDs, func(i, j int) bool { return t.cards[cardIDs[i]].name < t.cards[cardIDs[j]].name })
	for _, id := range cardIDs {
		c, err := t.e.svc.CreditCards.FindByID(ctx, id)
		if err != nil {
			return nil, t.e.fail(err)
		}
		before := t.cards[id]
		if before.before != c.CreditLimit {
			out = append(out, newChange("Limite disponível do cartão "+before.name, brl(before.before.Float()), brl(c.CreditLimit.Float())))
		}
	}

	type invoiceAfter struct {
		id  uuid.UUID
		inv domain.Invoice
	}
	seen := map[uuid.UUID]bool{}
	var afters []invoiceAfter
	for _, id := range invoiceIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		inv, err := t.e.svc.Invoices.FindByID(ctx, id)
		if err != nil {
			return nil, t.e.fail(err)
		}
		afters = append(afters, invoiceAfter{id: id, inv: inv})
	}
	sort.Slice(afters, func(i, j int) bool {
		if !afters[i].inv.DueDate.Equal(afters[j].inv.DueDate) {
			return afters[i].inv.DueDate.Before(afters[j].inv.DueDate)
		}
		return afters[i].id.String() < afters[j].id.String()
	})
	for _, a := range afters {
		name := ""
		if a.inv.CreditCardID != nil {
			name = t.cards[*a.inv.CreditCardID].name
		}
		if name == "" {
			name = Sanitize(a.inv.CreditCard.Name, MaxDescription)
		}
		label := fmt.Sprintf("Total da fatura do cartão %s (vence em %s)", name, a.inv.DueDate.Format("02/01/2006"))
		after := a.inv.Amount.Abs()
		if before, ok := t.invoices[a.id]; ok {
			if before != after {
				out = append(out, newChange(label, brl(before.Float()), brl(after.Float())))
			}
			continue
		}
		out = append(out, Change{Label: label, After: strp(brl(after.Float()))})
	}
	return out, nil
}

type dupMatch struct {
	Description string `gorm:"column:description"`
	Date        string `gorm:"column:date"`
}

func (e *writeEnv) findDuplicates(ctx context.Context, amount float64, date time.Time, walletID, cardID *uuid.UUID, transfer bool) ([]dupMatch, error) {
	from, to := date.AddDate(0, 0, -1).Format(dateLayout), date.AddDate(0, 0, 1).Format(dateLayout)
	args := []any{e.userID, int64(money.FromFloat(amount).Abs()), from, to}
	scope := ""
	switch {
	case cardID != nil:
		scope = `AND m.invoice_id IN (SELECT i.id FROM invoices i WHERE i.credit_card_id = ? AND i.user_id = m.user_id)`
		args = append(args, *cardID)
	case transfer && walletID != nil:
		scope = `AND m.wallet_id = ? AND m.type_payment = 'internal_transfer' AND m.amount_cents < 0`
		args = append(args, *walletID)
	case walletID != nil:
		scope = `AND m.wallet_id = ? AND m.type_payment NOT IN
			('credit_card', 'internal_transfer', 'invoice_payment', 'invoice_advance_payment', 'invoice_remainder')`
		args = append(args, *walletID)
	default:
		return nil, nil
	}
	var rows []dupMatch
	err := e.svc.Tx.WithContext(ctx).Raw(`
		SELECT m.description AS description, m.date::text AS date FROM movements m
		WHERE m.user_id = ? AND ABS(m.amount_cents) = ?
		  AND m.date BETWEEN ?::date AND ?::date `+scope+`
		ORDER BY m.date, m.date_create LIMIT 3`, args...).Scan(&rows).Error
	if err != nil {
		return nil, e.fail(err)
	}
	return rows, nil
}

func duplicateWarning(prefix string, rows []dupMatch, amount float64, where string) string {
	first := rows[0]
	text := fmt.Sprintf("%sPossível duplicata: já existe \"%s\" de %s em %s %s",
		prefix, Sanitize(first.Description, MaxDescription), brl(amount), brDate(first.Date), where)
	if len(rows) > 1 {
		text += fmt.Sprintf(" (e mais %d parecida(s))", len(rows)-1)
	}
	return text + "."
}

func (e *writeEnv) lockRow(ctx context.Context, table string, id uuid.UUID) error {
	var one int
	return e.svc.Tx.WithContext(ctx).Raw(
		"SELECT 1 FROM "+table+" WHERE id = ? AND user_id = ? FOR UPDATE", id, e.userID).Scan(&one).Error
}

func newWriteEnv(ctx context.Context, d Deps, svc WriteServices) *writeEnv {
	return &writeEnv{d: d, svc: svc, userID: authentication.UserIDFromContext(ctx), now: d.now()}
}
