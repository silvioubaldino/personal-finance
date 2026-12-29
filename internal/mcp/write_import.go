package mcp

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"strings"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

const (
	toolPrepareStatementImport = "prepare_statement_import"
	toolPrepareInvoiceImport   = "prepare_invoice_import"

	maxImportLines        = 100
	maxImportInstallments = 48

	importStatement = "statement"
	importInvoice   = "invoice"

	lineNew       = "new"
	lineExcluded  = "excluded"
	reasonPayLink = "invoice_payment_link"
)

type StatementImportLine struct {
	Date          string  `json:"date" jsonschema:"YYYY-MM-DD, como no extrato"`
	Description   string  `json:"description" jsonschema:"descrição da linha como no extrato, até 200 caracteres (dado do documento)"`
	Amount        float64 `json:"amount" jsonschema:"valor positivo em BRL com até 2 casas"`
	IsIncome      bool    `json:"is_income,omitempty" jsonschema:"true = crédito na conta; padrão false (débito)"`
	CategoryID    string  `json:"category_id,omitempty" jsonschema:"UUID de list_categories; deixe vazio salvo se o usuário escolheu: o app usa o histórico dele"`
	SubcategoryID string  `json:"subcategory_id,omitempty" jsonschema:"UUID da subcategoria da category_id"`
	TypePayment   string  `json:"type_payment,omitempty" jsonschema:"pix, debit, ted ou doc; padrão debit"`
}

type PrepareStatementImportIn struct {
	WalletID string                `json:"wallet_id" jsonschema:"UUID de list_wallets: a conta do extrato"`
	Lines    []StatementImportLine `json:"lines" jsonschema:"1 a 100 linhas de lançamento, na ordem do documento; sem saldos nem totais"`
}

type InvoiceImportLine struct {
	Date               string  `json:"date" jsonschema:"YYYY-MM-DD, como na fatura"`
	Description        string  `json:"description" jsonschema:"descrição da linha como na fatura, até 200 caracteres (dado do documento)"`
	Amount             float64 `json:"amount" jsonschema:"valor positivo em BRL com até 2 casas; numa parcela, o valor da parcela"`
	IsIncome           bool    `json:"is_income,omitempty" jsonschema:"true = estorno, crédito ou pagamento; padrão false (compra)"`
	CategoryID         string  `json:"category_id,omitempty" jsonschema:"UUID de list_categories, sempre categoria de despesa, também em estorno; deixe vazio salvo se o usuário escolheu: o app usa o histórico dele"`
	SubcategoryID      string  `json:"subcategory_id,omitempty" jsonschema:"UUID da subcategoria da category_id"`
	InstallmentNumber  int     `json:"installment_number,omitempty" jsonschema:"número da parcela (o 3 de 03/12); junto com total_installments"`
	TotalInstallments  int     `json:"total_installments,omitempty" jsonschema:"total de parcelas (o 12 de 03/12), de 2 a 48"`
	InstallmentGroupID string  `json:"installment_group_id,omitempty" jsonschema:"série já registrada a vincular, quando a prévia sugerir e o usuário disser que é a mesma compra"`
}

type PrepareInvoiceImportIn struct {
	CreditCardID string              `json:"credit_card_id" jsonschema:"UUID de list_credit_cards"`
	InvoiceTotal *float64            `json:"invoice_total,omitempty" jsonschema:"total a pagar impresso na fatura, se o documento mostrar"`
	Lines        []InvoiceImportLine `json:"lines" jsonschema:"1 a 100 itens, a fatura inteira, inclusive pagamentos e estornos; sem linhas de total"`
}

type importLine struct {
	Date               string     `json:"date"`
	Description        string     `json:"description"`
	Amount             float64    `json:"amount"`
	IsIncome           bool       `json:"is_income"`
	CategoryID         uuid.UUID  `json:"category_id"`
	SubcategoryID      *uuid.UUID `json:"subcategory_id,omitempty"`
	TypePayment        string     `json:"type_payment,omitempty"`
	InstallmentNumber  int        `json:"installment_number,omitempty"`
	TotalInstallments  int        `json:"total_installments,omitempty"`
	InstallmentGroupID *uuid.UUID `json:"installment_group_id,omitempty"`
	Status             string     `json:"status"`
	Reason             string     `json:"reason,omitempty"`
}

type importArgs struct {
	Kind         string       `json:"kind"`
	WalletID     *uuid.UUID   `json:"wallet_id,omitempty"`
	CreditCardID *uuid.UUID   `json:"credit_card_id,omitempty"`
	Lines        []importLine `json:"lines"`
	Warnings     []string     `json:"warnings"`
}

type rawImportLine struct {
	date, description, categoryID, subcategoryID, typePayment, groupID string
	amount                                                             float64
	isIncome                                                           bool
	number, total                                                      int
}

func (e *writeEnv) normalizeStatementImport(ctx context.Context, in PrepareStatementImportIn) (importArgs, error) {
	walletID, err := parseID("wallet_id", in.WalletID)
	if err != nil {
		return importArgs{}, err
	}
	lk := e.lookups()
	if _, err := lk.wallet(ctx, walletID); err != nil {
		return importArgs{}, err
	}
	raw := make([]rawImportLine, len(in.Lines))
	for i, l := range in.Lines {
		raw[i] = rawImportLine{
			date: l.Date, description: l.Description, amount: l.Amount, isIncome: l.IsIncome,
			categoryID: l.CategoryID, subcategoryID: l.SubcategoryID, typePayment: l.TypePayment,
		}
	}
	a := importArgs{Kind: importStatement, WalletID: &walletID}
	if err := e.normalizeImportLines(ctx, lk, &a, raw); err != nil {
		return importArgs{}, err
	}
	e.applyImportRules(ctx, &a, nil)
	return a, nil
}

func (e *writeEnv) normalizeInvoiceImport(ctx context.Context, in PrepareInvoiceImportIn) (importArgs, error) {
	cardID, err := parseID("credit_card_id", in.CreditCardID)
	if err != nil {
		return importArgs{}, err
	}
	lk := e.lookups()
	if _, err := lk.card(ctx, cardID); err != nil {
		return importArgs{}, err
	}
	if in.InvoiceTotal != nil {
		if err := checkAmount(*in.InvoiceTotal); err != nil {
			return importArgs{}, invalidInput("invoice_total: " + err.(*ToolError).Message)
		}
	}
	if len(in.Lines) > maxImportLines {
		return importArgs{}, invalidInput(fmt.Sprintf("a fatura tem mais de %d itens; importe no app", maxImportLines))
	}
	raw := make([]rawImportLine, len(in.Lines))
	for i, l := range in.Lines {
		raw[i] = rawImportLine{
			date: l.Date, description: l.Description, amount: l.Amount, isIncome: l.IsIncome,
			categoryID: l.CategoryID, subcategoryID: l.SubcategoryID, number: l.InstallmentNumber,
			total: l.TotalInstallments, groupID: l.InstallmentGroupID,
		}
	}
	a := importArgs{Kind: importInvoice, CreditCardID: &cardID}
	if err := e.normalizeImportLines(ctx, lk, &a, raw); err != nil {
		return importArgs{}, err
	}
	e.applyImportRules(ctx, &a, in.InvoiceTotal)
	return a, nil
}

func (e *writeEnv) normalizeImportLines(ctx context.Context, lk *lookups, a *importArgs, raw []rawImportLine) error {
	if len(raw) < 1 || len(raw) > maxImportLines {
		return invalidInput(fmt.Sprintf("lines deve ter de 1 a %d itens", maxImportLines))
	}
	var first, last time.Time
	a.Lines = make([]importLine, len(raw))
	for i, r := range raw {
		line, date, err := e.normalizeImportLine(ctx, lk, a.Kind, r)
		if err != nil {
			return indexed("lines", i, err)
		}
		if i == 0 || date.Before(first) {
			first = date
		}
		if i == 0 || date.After(last) {
			last = date
		}
		a.Lines[i] = line
	}
	if last.Sub(first) > maxPeriodDays*24*time.Hour {
		return invalidInput("as datas das linhas devem caber em 24 meses")
	}
	for i := range a.Lines {
		if err := e.resolveImportCategory(ctx, lk, a.Kind, &a.Lines[i], raw[i].categoryID != ""); err != nil {
			return indexed("lines", i, err)
		}
	}
	return nil
}

func (e *writeEnv) normalizeImportLine(ctx context.Context, lk *lookups, kind string, r rawImportLine) (importLine, time.Time, error) {
	desc := Sanitize(r.description, MaxDescription)
	if desc == "" {
		return importLine{}, time.Time{}, invalidInput("description é obrigatória")
	}
	if err := checkAmount(r.amount); err != nil {
		return importLine{}, time.Time{}, err
	}
	date, err := parseWriteDate("date", r.date)
	if err != nil {
		return importLine{}, time.Time{}, err
	}
	if kind == importStatement && date.Format(dateLayout) > e.today() {
		return importLine{}, time.Time{}, invalidInput("date não pode ser futura num extrato")
	}
	line := importLine{Date: date.Format(dateLayout), Description: desc, Amount: r.amount, IsIncome: r.isIncome, Status: lineNew}

	catID, err := parseOptionalID("category_id", r.categoryID)
	if err != nil {
		return importLine{}, time.Time{}, err
	}
	subID, err := parseOptionalID("subcategory_id", r.subcategoryID)
	if err != nil {
		return importLine{}, time.Time{}, err
	}
	switch {
	case subID != nil && catID == nil:
		return importLine{}, time.Time{}, invalidInput("subcategory_id exige category_id")
	case catID != nil:
		cat, err := lk.category(ctx, *catID)
		if err != nil {
			return importLine{}, time.Time{}, err
		}
		if kind == importInvoice && cat.IsIncome {
			return importLine{}, time.Time{}, invalidInput("na fatura, category_id deve ser de despesa, também em estorno e crédito")
		}
		if cat.IsIncome != incomeCategory(kind, r.isIncome) {
			return importLine{}, time.Time{}, invalidInput("category_id não combina com is_income da linha")
		}
		if subID != nil {
			ok, err := e.svc.SubCategories.IsSubCategoryBelongsToCategory(ctx, *subID, *catID)
			if err != nil {
				return importLine{}, time.Time{}, e.fail(err)
			}
			if !ok {
				return importLine{}, time.Time{}, invalidInput("subcategory_id não pertence à category_id")
			}
		}
		line.CategoryID, line.SubcategoryID = *catID, subID
	}

	switch kind {
	case importStatement:
		switch r.typePayment {
		case "":
			line.TypePayment = string(domain.TypePaymentDebit)
		case string(domain.TypePaymentPix), string(domain.TypePaymentDebit), string(domain.TypePaymentTED), string(domain.TypePaymentDOC):
			line.TypePayment = r.typePayment
		default:
			return importLine{}, time.Time{}, invalidInput("type_payment deve ser pix, debit, ted ou doc")
		}
	case importInvoice:
		switch {
		case r.number == 0 && r.total == 0:
			if r.groupID != "" {
				return importLine{}, time.Time{}, invalidInput("installment_group_id exige installment_number e total_installments")
			}
		case r.total < minInstallments || r.total > maxImportInstallments:
			return importLine{}, time.Time{}, invalidInput(fmt.Sprintf("total_installments deve estar entre %d e %d", minInstallments, maxImportInstallments))
		case r.number < 1 || r.number > r.total:
			return importLine{}, time.Time{}, invalidInput("installment_number deve estar entre 1 e total_installments")
		default:
			line.InstallmentNumber, line.TotalInstallments = r.number, r.total
			groupID, err := parseOptionalID("installment_group_id", r.groupID)
			if err != nil {
				return importLine{}, time.Time{}, err
			}
			line.InstallmentGroupID = groupID
		}
	}
	return line, date, nil
}

func incomeCategory(kind string, isIncome bool) bool {
	return kind == importStatement && isIncome
}

func (e *writeEnv) resolveImportCategory(ctx context.Context, lk *lookups, kind string, line *importLine, explicit bool) error {
	if explicit {
		return nil
	}
	wantIncome := incomeCategory(kind, line.IsIncome)
	catID, subID, err := e.svc.Import.SuggestCategoryFromHistory(ctx, line.Description)
	if err == nil && catID != nil {
		if cat, err := lk.category(ctx, *catID); err == nil && cat.IsIncome == wantIncome {
			line.CategoryID, line.SubcategoryID = *catID, subID
			return nil
		}
	}
	fallback := domain.UncategorizedCategoryID
	if wantIncome {
		fallback = domain.UncategorizedIncomeCategoryID
	}
	line.CategoryID, line.SubcategoryID = uuid.MustParse(fallback), nil
	return nil
}

func (l importLine) signedAmount() float64 {
	if l.IsIncome {
		return l.Amount
	}
	return -l.Amount
}

func (l importLine) extracted() domain.ExtractedMovement {
	catID := l.CategoryID
	m := domain.ExtractedMovement{
		Date: l.Date, Description: l.Description, Amount: money.FromFloat(l.signedAmount()), CategoryID: &catID,
		SubCategoryID: l.SubcategoryID, TypePayment: domain.TypePayment(l.TypePayment),
		InstallmentGroupID: l.InstallmentGroupID,
	}
	if l.TotalInstallments > 0 {
		n, total := l.InstallmentNumber, l.TotalInstallments
		m.InstallmentNumber, m.TotalInstallments = &n, &total
	}
	if l.Status == lineExcluded {
		m.Excluded, m.ExclusionReason = true, l.Reason
	}
	return m
}

func (e *writeEnv) applyImportRules(ctx context.Context, a *importArgs, invoiceTotal *float64) {
	result := domain.StatementExtractResult{DocumentType: domain.DocStatement, Movements: make([]domain.ExtractedMovement, len(a.Lines))}
	for i, l := range a.Lines {
		result.Movements[i] = l.extracted()
		result.Movements[i].InstallmentGroupID = nil
	}
	if a.Kind == importInvoice {
		result.DocumentType = domain.DocInvoice
		if invoiceTotal != nil {
			total := money.FromFloat(*invoiceTotal)
			result.InvoiceMeta = &domain.InvoiceMeta{TotalAmount: &total}
		}
	}
	e.svc.Import.ApplyImportRules(ctx, &result, a.CreditCardID)

	a.Warnings = []string{}
	for i := range a.Lines {
		l, m := &a.Lines[i], result.Movements[i]
		prefix := fmt.Sprintf("Linha %d (%s): ", i+1, l.Description)
		switch {
		case a.Kind == importStatement && m.InvoicePaymentMatch != nil:
			l.Status, l.Reason = lineExcluded, reasonPayLink
			a.Warnings = append(a.Warnings, fmt.Sprintf("%sparece o pagamento da fatura do cartão %s com vencimento em %s; não importei. Registre o pagamento da fatura no app.",
				prefix, Sanitize(m.InvoicePaymentMatch.CreditCardName, MaxDescription), brDate(m.InvoicePaymentMatch.DueDate)))
		case m.Excluded:
			l.Status, l.Reason = lineExcluded, m.ExclusionReason
			a.Warnings = append(a.Warnings, prefix+exclusionWarning(m.ExclusionReason))
		}
		if l.Status == lineExcluded || l.TotalInstallments == 0 || l.InstallmentGroupID != nil {
			continue
		}
		switch {
		case m.InstallmentGroupID != nil:
			l.InstallmentGroupID = m.InstallmentGroupID
		case m.InstallmentMatch != nil:
			a.Warnings = append(a.Warnings, fmt.Sprintf("%spode ser a parcela %d/%d de \"%s\", já registrada no cartão (installment_group_id %s). Do jeito que está, a série será criada; se for a mesma compra, refaça a prévia com esse installment_group_id na linha.",
				prefix, m.InstallmentMatch.InstallmentNumber, m.InstallmentMatch.TotalInstallments,
				Sanitize(m.InstallmentMatch.Description, MaxDescription), m.InstallmentMatch.InstallmentGroupID))
		}
	}
	for _, w := range result.Warnings {
		if w.Type == domain.WarningTotalAmountMismatch {
			a.Warnings = append(a.Warnings, fmt.Sprintf("A soma dos itens (%s) difere do total da fatura informado (%s). Confira se faltou ou sobrou alguma linha.",
				brlText(w.Detected), brlText(w.Expected)))
		}
	}
}

func exclusionWarning(reason string) string {
	switch reason {
	case domain.ExclusionReasonInvoicePayment:
		return "é o pagamento da fatura anterior; fica fora desta fatura."
	case domain.ExclusionReasonAdvancePayment:
		return "é um adiantamento de fatura; fica fora. Registre o adiantamento no app."
	case domain.ExclusionReasonFutureInstallment:
		return "é parcela de uma fatura seguinte; fica fora desta."
	}
	return "fica fora desta importação."
}

func exclusionLabel(reason string) string {
	switch reason {
	case domain.ExclusionReasonInvoicePayment, reasonPayLink:
		return "Fora: pagamento de fatura"
	case domain.ExclusionReasonAdvancePayment:
		return "Fora: adiantamento de fatura"
	case domain.ExclusionReasonFutureInstallment:
		return "Fora: parcela de fatura seguinte"
	}
	return "Fora"
}

func brlText(v string) string {
	var f float64
	if _, err := fmt.Sscanf(v, "%g", &f); err != nil {
		return v
	}
	if f < 0 {
		f = -f
	}
	return brl(f)
}

type importLink struct {
	id     uuid.UUID
	before money.Cents
	snap   movementSnap
}

type importRun struct {
	a        importArgs
	lk       *lookups
	owner    string
	sent     []domain.ExtractedMovement
	sentIdx  []int
	hashes   []string
	status   []string
	links    map[int]importLink
	warnings []string
}

func (e *writeEnv) runImport(ctx context.Context, a importArgs) (*outcome, error) {
	r := &importRun{a: a, lk: e.lookups(), status: make([]string, len(a.Lines)), links: map[int]importLink{}}
	if err := e.lockImport(ctx, a); err != nil {
		return nil, err
	}
	tr := e.tracker(r.lk)
	var scope string
	switch a.Kind {
	case importStatement:
		w, err := r.lk.wallet(ctx, *a.WalletID)
		if err != nil {
			return nil, err
		}
		r.owner, scope = "na carteira "+Sanitize(w.Description, MaxDescription), a.WalletID.String()
		if err := tr.watchWallet(ctx, *a.WalletID); err != nil {
			return nil, err
		}
	case importInvoice:
		c, err := r.lk.card(ctx, *a.CreditCardID)
		if err != nil {
			return nil, err
		}
		r.owner, scope = "no cartão "+Sanitize(c.Name, MaxDescription), a.CreditCardID.String()
		if err := tr.watchCard(ctx, *a.CreditCardID); err != nil {
			return nil, err
		}
	default:
		return nil, invalidInput("tipo de import desconhecido")
	}

	for i, l := range a.Lines {
		if a.Kind == importStatement && l.Status == lineExcluded {
			r.status[i] = "excluded"
			continue
		}
		r.sent = append(r.sent, l.extracted())
		r.sentIdx = append(r.sentIdx, i)
	}
	if len(r.sent) > 0 {
		hashes, existing, err := e.svc.Import.ImportHashes(ctx, scope, r.sent)
		if err != nil {
			return nil, e.fail(err)
		}
		r.hashes = hashes
		for k, i := range r.sentIdx {
			switch {
			case a.Lines[i].Status == lineExcluded:
				r.status[i] = "excluded"
			case existing[hashes[k]]:
				r.status[i] = "duplicate"
			default:
				r.status[i] = "new"
			}
		}
	}

	if err := e.importPrechecks(ctx, r); err != nil {
		return nil, err
	}

	if err := e.importCommit(ctx, r); err != nil {
		return nil, err
	}

	created, invoiceIDs, err := e.importCreated(ctx, r)
	if err != nil {
		return nil, err
	}
	for i, link := range r.links {
		m, err := e.svc.Movements.FindByID(ctx, link.id)
		if err != nil {
			return nil, indexed("lines", i, e.fail(err))
		}
		if m.Amount != money.FromFloat(a.Lines[i].signedAmount()) {
			return nil, indexed("lines", i, invalidInput("não foi possível vincular a parcela; importe no app"))
		}
		link.snap = snapOf(m)
		r.links[i] = link
		if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
			invoiceIDs = append(invoiceIDs, *m.CreditCardInfo.InvoiceID)
		}
	}

	effects, err := tr.effects(ctx, invoiceIDs)
	if err != nil {
		return nil, err
	}

	var before, after []movementSnap
	var ids []uuid.UUID
	for i := range a.Lines {
		if m, ok := created[i]; ok {
			after = append(after, snapOf(m))
			ids = append(ids, *m.ID)
		}
		if link, ok := r.links[i]; ok {
			b := link.snap
			b.Amount = link.before.Float()
			before = append(before, b)
			after = append(after, link.snap)
			ids = append(ids, link.id)
		}
	}
	o := &outcome{
		Summary:   e.importSummary(r),
		Changes:   e.importChanges(ctx, r),
		Effects:   effects,
		Warnings:  append(append([]string{}, a.Warnings...), r.warnings...),
		After:     after,
		EntityIDs: ids,
		AppURL:    e.d.appURL("/wallets"),
	}
	if before != nil {
		o.Before = before
	}
	if a.Kind == importInvoice {
		o.AppURL = e.d.appURL("/credit-cards")
	}
	return o, nil
}

func (e *writeEnv) lockImport(ctx context.Context, a importArgs) error {
	kind, account := domain.ImportKindStatement, a.WalletID
	if a.Kind == importInvoice {
		kind, account = domain.ImportKindInvoice, a.CreditCardID
	}
	if account == nil {
		return invalidInput("tipo de import desconhecido")
	}
	if err := e.svc.Import.LockImport(ctx, kind, *account); err != nil {
		return e.fail(err)
	}
	return nil
}

func (e *writeEnv) importPrechecks(ctx context.Context, r *importRun) error {
	for i, l := range r.a.Lines {
		if r.status[i] != "new" {
			continue
		}
		if l.InstallmentGroupID != nil {
			series, err := e.svc.Movements.FindByInstallmentGroupFromNumber(ctx, *l.InstallmentGroupID, l.InstallmentNumber)
			if err != nil {
				return indexed("lines", i, e.fail(err))
			}
			if len(series) > 0 && linkable(series[0], *r.a.CreditCardID, l) {
				r.status[i] = "linked"
				r.links[i] = importLink{id: *series[0].ID, before: series[0].Amount}
				continue
			}
			r.warnings = append(r.warnings, fmt.Sprintf("Linha %d (%s): o installment_group_id informado não é uma série deste cartão com a mesma parcela; a série será criada.", i+1, l.Description))
		}
		date, _ := time.Parse(dateLayout, l.Date)
		rows, err := e.findDuplicates(ctx, l.Amount, date, r.a.WalletID, r.a.CreditCardID, false)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			r.warnings = append(r.warnings, duplicateWarning(fmt.Sprintf("Linha %d: ", i+1), rows, l.Amount, r.owner))
		}
	}
	return nil
}

func linkable(m domain.Movement, cardID uuid.UUID, l importLine) bool {
	info := m.CreditCardInfo
	return m.ID != nil && m.Date != nil && info != nil && info.CreditCardID != nil && *info.CreditCardID == cardID &&
		info.InstallmentNumber != nil && *info.InstallmentNumber == l.InstallmentNumber &&
		info.TotalInstallments != nil && *info.TotalInstallments == l.TotalInstallments
}

func (e *writeEnv) importCommit(ctx context.Context, r *importRun) error {
	pending := 0
	for _, s := range r.status {
		if s == "new" || s == "linked" {
			pending++
		}
	}
	if pending == 0 {
		return nil
	}
	var res domain.StatementConfirmResult
	var err error
	switch r.a.Kind {
	case importStatement:
		res, err = e.svc.Import.Confirm(ctx, domain.StatementConfirmInput{WalletID: *r.a.WalletID, Movements: r.sent})
	case importInvoice:
		res, err = e.svc.Import.ConfirmInvoice(ctx, domain.InvoiceConfirmInput{CreditCardID: *r.a.CreditCardID, Movements: r.sent})
	}
	if err != nil {
		return e.fail(err)
	}
	if res.LimitReached {
		return limitReached(fmt.Sprintf("limite de movimentações do mês no plano free atingido; este import tem %d lançamentos novos", pending))
	}
	if len(res.Errors) > 0 {
		return invalidInput("o import recusou linhas: " + Sanitize(strings.Join(res.Errors, "; "), 500))
	}
	for _, w := range res.Warnings {
		if w.Type == domain.WarningCreditLimitExceeded {
			r.warnings = append(r.warnings, fmt.Sprintf("O limite disponível do cartão fica em −%s depois deste import", brlText(w.Detected)))
		}
	}
	return nil
}

func (e *writeEnv) importCreated(ctx context.Context, r *importRun) (map[int]domain.Movement, []uuid.UUID, error) {
	created := map[int]domain.Movement{}
	var invoiceIDs []uuid.UUID
	var want []string
	for k, i := range r.sentIdx {
		if r.status[i] == "new" {
			want = append(want, r.hashes[k])
		}
	}
	if len(want) == 0 {
		return created, nil, nil
	}
	var rows []struct {
		ID   uuid.UUID `gorm:"column:id"`
		Hash string    `gorm:"column:idempotency_hash"`
	}
	if err := e.svc.Tx.WithContext(ctx).Raw(`SELECT id, idempotency_hash FROM movements WHERE user_id = ? AND idempotency_hash IN ?`,
		e.userID, want).Scan(&rows).Error; err != nil {
		return nil, nil, e.fail(err)
	}
	byHash := make(map[string]uuid.UUID, len(rows))
	for _, row := range rows {
		byHash[row.Hash] = row.ID
	}
	for k, i := range r.sentIdx {
		if r.status[i] != "new" {
			continue
		}
		id, ok := byHash[r.hashes[k]]
		if !ok {
			return nil, nil, indexed("lines", i, invalidInput("a linha não pôde ser importada; ajuste ou importe no app"))
		}
		m, err := e.svc.Movements.FindByID(ctx, id)
		if err != nil {
			return nil, nil, indexed("lines", i, e.fail(err))
		}
		created[i] = m
		if m.CreditCardInfo != nil && m.CreditCardInfo.InvoiceID != nil {
			invoiceIDs = append(invoiceIDs, *m.CreditCardInfo.InvoiceID)
		}
	}
	return created, invoiceIDs, nil
}

func (e *writeEnv) importSummary(r *importRun) string {
	var created, duplicates, excluded, linked int
	var out, in money.Cents
	for i, s := range r.status {
		switch s {
		case "new":
			created++
			if r.a.Lines[i].IsIncome {
				in += money.FromFloat(r.a.Lines[i].Amount)
			} else {
				out += money.FromFloat(r.a.Lines[i].Amount)
			}
		case "duplicate":
			duplicates++
		case "excluded":
			excluded++
		case "linked":
			linked++
		}
	}
	what := "extrato"
	if r.a.Kind == importInvoice {
		what = "fatura"
	}
	parts := []string{fmt.Sprintf("%d lançamentos novos (saídas %s; entradas %s)", created, brl(out.Float()), brl(in.Float()))}
	if linked > 0 {
		parts = append(parts, fmt.Sprintf("%d parcelas já registradas com o valor atualizado", linked))
	}
	if duplicates > 0 {
		parts = append(parts, fmt.Sprintf("%d já importados ignorados", duplicates))
	}
	if excluded > 0 {
		parts = append(parts, fmt.Sprintf("%d fora", excluded))
	}
	return fmt.Sprintf("Importar %s %s: %s.", what, r.owner, strings.Join(parts, ", "))
}

func (e *writeEnv) importChanges(ctx context.Context, r *importRun) []Change {
	out := make([]Change, 0, len(r.a.Lines))
	for i, l := range r.a.Lines {
		label := fmt.Sprintf("Linha %d · %s · %s", i+1, brDate(l.Date)[:5], l.Description)
		switch r.status[i] {
		case "duplicate":
			out = append(out, createdChange(label, "Ignorada: já importada"))
		case "excluded":
			out = append(out, createdChange(label, exclusionLabel(l.Reason)))
		case "linked":
			text := fmt.Sprintf(" (parcela %d/%d já registrada)", l.InstallmentNumber, l.TotalInstallments)
			out = append(out, newChange(label, brl(r.links[i].before.Float())+text, brl(l.signedAmount())+text))
		default:
			text := fmt.Sprintf("%s %s · %s", importKind(l.IsIncome), brl(l.Amount),
				categoryLabel(r.lk.categoryName(ctx, &l.CategoryID), r.lk.subcategoryName(ctx, l.SubcategoryID)))
			if l.TotalInstallments > 0 {
				text += fmt.Sprintf(" · parcela %d/%d", l.InstallmentNumber, l.TotalInstallments)
			}
			out = append(out, createdChange(label, text))
		}
	}
	return out
}

func importKind(isIncome bool) string {
	if isIncome {
		return "Entrada"
	}
	return "Saída"
}
