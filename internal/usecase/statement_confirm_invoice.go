package usecase

import (
	"context"
	"fmt"
	"math"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/metrics"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type invoiceLine struct {
	item   domain.ExtractedMovement
	date   time.Time
	hash   string
	series []domain.Movement
}

func (l invoiceLine) isInstallment() bool {
	return l.item.InstallmentNumber != nil && l.item.TotalInstallments != nil
}

func (l invoiceLine) linkKey() (domain.InstallmentKey, bool) {
	if l.item.InstallmentGroupID == nil || !l.isInstallment() {
		return domain.InstallmentKey{}, false
	}
	return domain.InstallmentKey{GroupID: *l.item.InstallmentGroupID, Number: *l.item.InstallmentNumber}, true
}

func (l invoiceLine) remainingInstallments() int {
	if l.isInstallment() {
		if remaining := *l.item.TotalInstallments - *l.item.InstallmentNumber + 1; remaining > 1 {
			return remaining
		}
	}
	return 1
}

type invoiceImport struct {
	input        domain.InvoiceConfirmInput
	card         domain.CreditCard
	userID       string
	lines        []invoiceLine
	periodEnd    time.Time
	hasPeriodEnd bool
	existing     map[string]bool
	targets      map[domain.InstallmentKey]domain.Movement
	book         *invoiceBook

	movements  domain.MovementList
	amounts    map[uuid.UUID]float64
	limit      float64
	limitMoved bool
	result     domain.StatementConfirmResult
}

func (u *StatementUseCase) ConfirmInvoice(ctx context.Context, input domain.InvoiceConfirmInput) (domain.StatementConfirmResult, error) {
	userID := authentication.UserIDFromContext(ctx)
	if userID == "" {
		return domain.StatementConfirmResult{}, domain.ErrUnauthorized
	}

	if len(input.Movements) == 0 {
		return domain.StatementConfirmResult{}, domain.WrapInvalidInput(
			domain.New("no movements to import"),
			"validate input",
		)
	}

	result, err := u.confirmAtomically(ctx, domain.ImportKindInvoice, input.CreditCardID, len(input.Movements),
		func(ctx context.Context, tx *gorm.DB) (domain.StatementConfirmResult, error) {
			return u.confirmInvoiceInTx(ctx, tx, userID, input)
		})
	if err != nil {
		return domain.StatementConfirmResult{}, err
	}

	if result.Created > 0 {
		metrics.IncBusiness(ctx, "biz_invoice_imports_total", int64(result.Created))
	}

	return result, nil
}

func (u *StatementUseCase) confirmInvoiceInTx(
	ctx context.Context,
	tx *gorm.DB,
	userID string,
	input domain.InvoiceConfirmInput,
) (domain.StatementConfirmResult, error) {
	card, err := u.importStore.FindCreditCard(ctx, tx, input.CreditCardID)
	if err != nil {
		return domain.StatementConfirmResult{}, fmt.Errorf("find credit card: %w", err)
	}

	// Item de fatura nunca traz carteira — quem a fornece é o cartão, via
	// invoice.WalletID herdado da carteira default. Sem ela a fatura fica sem
	// conta de pagamento (AYD-004 §confirm-invoice, "Erros adicionais").
	if card.DefaultWalletID == nil {
		return domain.StatementConfirmResult{}, ErrCreditCardNoDefaultWallet
	}

	imp := &invoiceImport{
		input:   input,
		card:    card,
		userID:  userID,
		amounts: map[uuid.UUID]float64{},
	}
	imp.periodEnd, imp.hasPeriodEnd = domain.ResolveTargetInvoicePeriodEnd(card, invoiceReferenceDates(input.Movements))
	imp.plan()

	if imp.existing, err = u.importStore.FindExistingHashes(ctx, tx, imp.hashes()); err != nil {
		return domain.StatementConfirmResult{}, fmt.Errorf("find existing hashes: %w", err)
	}

	if err := u.loadInvoiceImport(ctx, tx, imp); err != nil {
		return domain.StatementConfirmResult{}, err
	}

	if err := imp.decide(); err != nil {
		return domain.StatementConfirmResult{}, err
	}

	if err := u.writeInvoiceImport(ctx, tx, imp); err != nil {
		return domain.StatementConfirmResult{}, err
	}

	return imp.result, nil
}

func (imp *invoiceImport) outside(line invoiceLine) bool {
	return line.item.Excluded || domain.IsInvoicePaymentDescription(line.item.Description) ||
		(line.isInstallment() && imp.hasPeriodEnd && line.date.After(imp.periodEnd))
}

// O Inter data a parcela pela compra original: posiciona na fatura importada.
func (imp *invoiceImport) purchaseDate(line invoiceLine) time.Time {
	if line.isInstallment() && imp.hasPeriodEnd {
		return domain.ShiftIntoInvoicePeriod(line.date, imp.periodEnd)
	}
	return line.date
}

func (imp *invoiceImport) plan() {
	count := len(imp.input.Movements)
	dates := make([]time.Time, count)
	amounts := make([]float64, count)
	descriptions := make([]string, count)
	valid := make([]bool, count)
	for i, m := range imp.input.Movements {
		date, err := time.Parse("2006-01-02", m.Date)
		if err != nil {
			continue
		}
		dates[i], amounts[i], descriptions[i], valid[i] = date, m.Amount, m.Description, true
	}

	scope := imp.input.CreditCardID.String()
	ordinals := domain.IdenticalLineOrdinals(dates, amounts, descriptions)
	hashes := hashValidLines(imp.userID, scope, dates, amounts, descriptions, valid)

	imp.lines = make([]invoiceLine, count)
	for i, m := range imp.input.Movements {
		line := invoiceLine{item: m, date: dates[i], hash: hashes[i]}
		if line.hash != "" && line.isInstallment() && !imp.outside(line) {
			line.series = imp.buildSeries(line, ordinals[i])
		}
		imp.lines[i] = line
	}
}

func (imp *invoiceImport) buildSeries(line invoiceLine, ordinal int) []domain.Movement {
	date := imp.purchaseDate(line)
	number, total := *line.item.InstallmentNumber, *line.item.TotalInstallments
	categoryID := resolveCategoryID(line.item.CategoryID, line.item.Amount,
		uuid.MustParse(domain.UncategorizedCategoryID), uuid.MustParse(domain.UncategorizedIncomeCategoryID))
	hash := line.hash
	cardID := imp.input.CreditCardID

	series := domain.Movement{
		Description:     line.item.Description,
		Amount:          line.item.Amount,
		Date:            &date,
		CategoryID:      &categoryID,
		SubCategoryID:   line.item.SubCategoryID,
		IdempotencyHash: &hash,
		TypePayment:     domain.TypePaymentCreditCard,
		CreditCardInfo: &domain.CreditCardMovement{
			CreditCardID:      &cardID,
			InstallmentNumber: &number,
			TotalInstallments: &total,
		},
	}.GenerateInstallmentMovements()

	for i := 1; i < len(series); i++ {
		instHash := domain.ComputeIdempotencyHashWithOrdinal(imp.userID, cardID.String(),
			*series[i].Date, series[i].Amount, series[i].Description, ordinal)
		series[i].IdempotencyHash = &instHash
	}

	return series
}

func (imp *invoiceImport) hashes() []string {
	var hashes []string
	for _, line := range imp.lines {
		if line.hash == "" {
			continue
		}
		hashes = append(hashes, line.hash)
		for i := 1; i < len(line.series); i++ {
			hashes = append(hashes, *line.series[i].IdempotencyHash)
		}
	}
	return hashes
}

func (imp *invoiceImport) pending(line invoiceLine) bool {
	return line.hash != "" && !imp.outside(line) && !imp.existing[line.hash]
}

func (imp *invoiceImport) linkTarget(line invoiceLine) (domain.Movement, bool) {
	key, ok := line.linkKey()
	if !ok {
		return domain.Movement{}, false
	}
	target, ok := imp.targets[key]
	if !ok {
		return domain.Movement{}, false
	}
	info := target.CreditCardInfo
	if target.ID == nil || target.Date == nil || info == nil ||
		info.CreditCardID == nil || *info.CreditCardID != imp.input.CreditCardID ||
		info.TotalInstallments == nil || *info.TotalInstallments != *line.item.TotalInstallments {
		return domain.Movement{}, false
	}
	return target, true
}

func (u *StatementUseCase) loadTargets(ctx context.Context, tx *gorm.DB, imp *invoiceImport, keys []domain.InstallmentKey, forUpdate bool) error {
	found, err := u.importStore.FindInstallments(ctx, tx, keys, forUpdate)
	if err != nil {
		return fmt.Errorf("find installment group: %w", err)
	}

	imp.targets = make(map[domain.InstallmentKey]domain.Movement, len(found))
	for _, m := range found {
		info := m.CreditCardInfo
		if info == nil || info.InstallmentGroupID == nil || info.InstallmentNumber == nil {
			continue
		}
		key := domain.InstallmentKey{GroupID: *info.InstallmentGroupID, Number: *info.InstallmentNumber}
		if _, ok := imp.targets[key]; !ok {
			imp.targets[key] = m
		}
	}
	return nil
}

type invoiceRef struct {
	id   *uuid.UUID
	date time.Time
}

func (imp *invoiceImport) refs() []invoiceRef {
	var refs []invoiceRef
	for _, line := range imp.lines {
		if !imp.pending(line) {
			continue
		}
		if target, ok := imp.linkTarget(line); ok {
			refs = append(refs, invoiceRef{id: target.CreditCardInfo.InvoiceID, date: *target.Date})
			continue
		}
		refs = append(refs, invoiceRef{id: imp.input.InvoiceID, date: imp.purchaseDate(line)})
		for i, installment := range line.series {
			if i == 0 || !imp.existing[*installment.IdempotencyHash] {
				refs = append(refs, invoiceRef{date: *installment.Date})
			}
		}
	}
	return refs
}

func (u *StatementUseCase) loadInvoiceImport(ctx context.Context, tx *gorm.DB, imp *invoiceImport) error {
	var keys []domain.InstallmentKey
	for _, line := range imp.lines {
		if key, ok := line.linkKey(); ok && imp.pending(line) {
			keys = append(keys, key)
		}
	}
	if len(keys) > 0 {
		if err := u.loadTargets(ctx, tx, imp, keys, false); err != nil {
			return err
		}
	}

	imp.book = &invoiceBook{card: imp.card}
	refs := imp.refs()
	if len(refs) == 0 {
		return nil
	}

	from, to := refs[0].date, refs[0].date
	var ids []uuid.UUID
	for _, ref := range refs {
		if ref.date.Before(from) {
			from = ref.date
		}
		if ref.date.After(to) {
			to = ref.date
		}
		if ref.id != nil {
			ids = append(ids, *ref.id)
		}
	}

	invoices, err := u.importStore.FindCardInvoices(ctx, tx, imp.input.CreditCardID, from, to, ids)
	if err != nil {
		return fmt.Errorf("find invoices: %w", err)
	}
	imp.book.add(invoices)

	receiving := map[uuid.UUID]bool{}
	for _, ref := range refs {
		if slot := imp.book.find(ref.id, ref.date); slot != nil {
			receiving[*slot.invoice.ID] = true
		}
	}
	if len(receiving) > 0 {
		lockIDs := make([]uuid.UUID, 0, len(receiving))
		for id := range receiving {
			lockIDs = append(lockIDs, id)
		}
		sortIDs(lockIDs)

		locked, err := u.importStore.LockInvoices(ctx, tx, lockIDs)
		if err != nil {
			return fmt.Errorf("lock invoices: %w", err)
		}
		if len(locked) != len(lockIDs) {
			return fmt.Errorf("lock invoices: %w", ErrImportInProgress)
		}
		imp.book.refresh(locked)
	}

	if len(keys) > 0 {
		return u.loadTargets(ctx, tx, imp, keys, true)
	}
	return nil
}

func (imp *invoiceImport) decide() error {
	if err := imp.rejectPaidTarget(); err != nil {
		return err
	}

	for i, line := range imp.lines {
		if line.hash == "" {
			imp.result.Errors = append(imp.result.Errors, fmt.Sprintf("movement #%d: invalid date '%s'", i+1, line.item.Date))
			imp.result.Skipped++
			continue
		}
		if imp.outside(line) {
			imp.result.Skipped++
			continue
		}
		if imp.existing[line.hash] {
			imp.result.Skipped += line.remainingInstallments()
			imp.result.AlreadyImported += line.remainingInstallments()
			continue
		}

		var err error
		switch target, linked := imp.linkTarget(line); {
		case linked:
			err = imp.link(line, target)
		case line.isInstallment():
			err = imp.addSeries(line)
		default:
			err = imp.addSingle(line)
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func (imp *invoiceImport) rejectPaidTarget() error {
	for _, line := range imp.lines {
		if !imp.pending(line) || line.item.InstallmentGroupID != nil {
			continue
		}
		if slot := imp.book.find(imp.input.InvoiceID, imp.purchaseDate(line)); slot != nil && slot.invoice.IsPaid {
			return ErrInvoiceAlreadyPaid
		}
	}
	return nil
}

func (imp *invoiceImport) consumeLimit(amount float64) {
	imp.limit += amount
	imp.limitMoved = true
}

func (imp *invoiceImport) warnExceededLimit(limit float64) {
	if math.Round(imp.limit*100) >= 0 || math.Round(limit*100) >= 0 {
		return
	}
	imp.result.Warnings = append(imp.result.Warnings, domain.ExtractWarning{
		Type:     domain.WarningCreditLimitExceeded,
		Detected: fmt.Sprintf("%.2f", limit),
	})
}

func (imp *invoiceImport) link(line invoiceLine, target domain.Movement) error {
	slot := imp.book.resolve(target.CreditCardInfo.InvoiceID, *target.Date)
	if slot.invoice.IsPaid {
		return ErrInvoiceAlreadyPaid
	}

	delta := line.item.Amount - target.Amount
	imp.consumeLimit(delta)
	slot.receive(delta)
	imp.amounts[*target.ID] = line.item.Amount
	target.Amount = line.item.Amount
	key, _ := line.linkKey()
	imp.targets[key] = target
	imp.result.Skipped += *line.item.TotalInstallments - *line.item.InstallmentNumber + 1
	return nil
}

func (imp *invoiceImport) walletFor(line invoiceLine) (*uuid.UUID, error) {
	slot := imp.book.resolve(imp.input.InvoiceID, imp.purchaseDate(line))
	if slot.invoice.IsPaid {
		return nil, ErrInvoiceAlreadyPaid
	}
	if slot.invoice.WalletID == nil {
		return imp.card.DefaultWalletID, nil
	}
	return slot.invoice.WalletID, nil
}

func (imp *invoiceImport) addSingle(line invoiceLine) error {
	walletID, err := imp.walletFor(line)
	if err != nil {
		return err
	}
	slot := imp.book.resolve(imp.input.InvoiceID, imp.purchaseDate(line))

	imp.consumeLimit(line.item.Amount)

	date, hash, cardID, id := imp.purchaseDate(line), line.hash, imp.input.CreditCardID, uuid.New()
	categoryID := resolveCategoryID(line.item.CategoryID, line.item.Amount,
		uuid.MustParse(domain.UncategorizedCategoryID), uuid.MustParse(domain.UncategorizedIncomeCategoryID))

	slot.receive(line.item.Amount)
	imp.movements = append(imp.movements, domain.Movement{
		ID:              &id,
		Description:     line.item.Description,
		Amount:          line.item.Amount,
		Date:            &date,
		WalletID:        walletID,
		CategoryID:      &categoryID,
		SubCategoryID:   line.item.SubCategoryID,
		IdempotencyHash: &hash,
		TypePayment:     domain.TypePaymentCreditCard,
		CreditCardInfo:  &domain.CreditCardMovement{InvoiceID: slot.invoice.ID, CreditCardID: &cardID},
	})
	imp.existing[line.hash] = true
	imp.result.Created++
	return nil
}

func (imp *invoiceImport) addSeries(line invoiceLine) error {
	walletID, err := imp.walletFor(line)
	if err != nil {
		return err
	}

	var (
		items []domain.Movement
		slots []*invoiceSlot
		total float64
	)
	for _, installment := range line.series {
		if imp.existing[*installment.IdempotencyHash] {
			imp.result.Skipped++
			imp.result.AlreadyImported++
			continue
		}

		slot := imp.book.resolve(nil, *installment.Date)
		if slot.invoice.IsPaid {
			imp.result.Errors = append(imp.result.Errors,
				fmt.Sprintf("Could not save installment '%s': invoice already paid", installment.Description))
			imp.result.Skipped++
			continue
		}

		id := uuid.New()
		info := *installment.CreditCardInfo
		info.InvoiceID = slot.invoice.ID
		installment.ID, installment.WalletID, installment.CreditCardInfo = &id, walletID, &info

		items = append(items, installment)
		slots = append(slots, slot)
		total += installment.Amount
	}

	if len(items) == 0 {
		return nil
	}

	imp.consumeLimit(total)

	for i, item := range items {
		slots[i].receive(item.Amount)
		imp.existing[*item.IdempotencyHash] = true
	}
	imp.movements = append(imp.movements, items...)
	imp.result.Created += len(items)
	return nil
}

func (u *StatementUseCase) writeInvoiceImport(ctx context.Context, tx *gorm.DB, imp *invoiceImport) error {
	newInvoices, deltas := imp.book.changes()

	if len(newInvoices) > 0 {
		if err := u.importStore.InsertInvoices(ctx, tx, newInvoices); err != nil {
			return fmt.Errorf("add invoices: %w", err)
		}
		metrics.IncBusiness(ctx, "biz_invoices_generated_total", int64(len(newInvoices)))
	}
	if len(imp.movements) > 0 {
		if err := u.importStore.InsertMovements(ctx, tx, imp.movements); err != nil {
			return fmt.Errorf("add movements: %w", err)
		}
	}
	if len(imp.amounts) > 0 {
		if err := u.importStore.UpdateMovementAmounts(ctx, tx, imp.amounts); err != nil {
			return fmt.Errorf("update movement amounts: %w", err)
		}
	}
	if len(deltas) > 0 {
		if err := u.importStore.AddInvoiceAmounts(ctx, tx, deltas); err != nil {
			return fmt.Errorf("update invoice amounts: %w", err)
		}
	}
	if imp.limitMoved {
		limit, err := u.importStore.AddCreditLimit(ctx, tx, imp.input.CreditCardID, imp.limit)
		if err != nil {
			return fmt.Errorf("update credit card limit: %w", err)
		}
		imp.warnExceededLimit(limit)
	}

	return nil
}
