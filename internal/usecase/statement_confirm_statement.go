package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"slices"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/clock"
	"personal-finance/pkg/log"
	"personal-finance/pkg/metrics"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type statementLine struct {
	item domain.ExtractedMovement
	date time.Time
	hash string
}

type occurrence struct {
	movement domain.Movement
	pending  bool
}

type movementUsage struct {
	limited bool
	loaded  bool
	saved   int64
	pending int64
}

type statementImport struct {
	walletID    uuid.UUID
	lines       []statementLine
	existing    map[string]bool
	occurrences map[domain.OccurrenceKey]*occurrence
	month       time.Time
	usage       movementUsage

	inserts []*occurrence
	links   map[uuid.UUID]domain.Movement
	wallets map[uuid.UUID]money.Cents
	result  domain.StatementConfirmResult
}

func (u *StatementUseCase) Confirm(ctx context.Context, input domain.StatementConfirmInput) (domain.StatementConfirmResult, error) {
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

	result, err := u.confirmAtomically(ctx, domain.ImportKindStatement, input.WalletID, len(input.Movements),
		func(ctx context.Context, tx *gorm.DB) (domain.StatementConfirmResult, error) {
			return u.confirmStatementInTx(ctx, tx, userID, input)
		})
	if err != nil {
		return domain.StatementConfirmResult{}, err
	}

	if result.Created > 0 {
		metrics.IncBusiness(ctx, "biz_statement_movements_imported_total", int64(result.Created))
	}
	if result.LimitReached {
		metrics.IncBusiness(ctx, "biz_plan_limit_hits_total", 1, metrics.String("limit_type", "movement"))
	}

	return result, nil
}

func newStatementImport(userID string, input domain.StatementConfirmInput) *statementImport {
	count := len(input.Movements)
	dates := make([]time.Time, count)
	amounts := make([]money.Cents, count)
	descriptions := make([]string, count)
	valid := make([]bool, count)
	for i, m := range input.Movements {
		date, err := time.Parse("2006-01-02", m.Date)
		if err != nil {
			continue
		}
		dates[i], amounts[i], descriptions[i], valid[i] = date, m.Amount, m.Description, true
	}
	hashes := hashValidLines(userID, input.WalletID.String(), dates, amounts, descriptions, valid)

	imp := &statementImport{
		walletID:    input.WalletID,
		lines:       make([]statementLine, count),
		occurrences: map[domain.OccurrenceKey]*occurrence{},
		links:       map[uuid.UUID]domain.Movement{},
		wallets:     map[uuid.UUID]money.Cents{},
	}
	for i, m := range input.Movements {
		imp.lines[i] = statementLine{item: m, date: dates[i], hash: hashes[i]}
	}
	return imp
}

func (imp *statementImport) hashes() []string {
	hashes := make([]string, 0, len(imp.lines))
	for _, line := range imp.lines {
		if line.hash != "" {
			hashes = append(hashes, line.hash)
		}
	}
	return hashes
}

func occurrenceKey(recurrentID uuid.UUID, date time.Time) domain.OccurrenceKey {
	return domain.OccurrenceKey{RecurrentID: recurrentID, Year: date.Year(), Month: date.Month()}
}

func (u *StatementUseCase) confirmStatementInTx(
	ctx context.Context,
	tx *gorm.DB,
	userID string,
	input domain.StatementConfirmInput,
) (domain.StatementConfirmResult, error) {
	imp := newStatementImport(userID, input)
	imp.month = clock.Now(ctx)

	if _, err := u.importStore.FindWallet(ctx, tx, input.WalletID); err != nil {
		return domain.StatementConfirmResult{}, fmt.Errorf("find wallet: %w", err)
	}

	var err error
	if imp.existing, err = u.importStore.FindExistingHashes(ctx, tx, imp.hashes()); err != nil {
		return domain.StatementConfirmResult{}, fmt.Errorf("find existing hashes: %w", err)
	}

	if err := u.loadStatementImport(ctx, tx, imp); err != nil {
		return domain.StatementConfirmResult{}, err
	}

	for i, line := range imp.lines {
		stop, err := u.applyStatementLine(ctx, tx, imp, i, line)
		if err != nil {
			return domain.StatementConfirmResult{}, err
		}
		if stop {
			break
		}
	}

	if err := u.flushStatementImport(ctx, tx, imp); err != nil {
		return domain.StatementConfirmResult{}, err
	}

	return imp.result, nil
}

func (imp *statementImport) paymentInvoiceIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, line := range imp.lines {
		if line.hash != "" && !imp.existing[line.hash] && line.item.InvoicePayment != nil {
			ids = append(ids, line.item.InvoicePayment.InvoiceID)
		}
	}
	sortIDs(ids)
	return slices.Compact(ids)
}

func (u *StatementUseCase) loadStatementImport(ctx context.Context, tx *gorm.DB, imp *statementImport) error {
	var cardIDs []uuid.UUID
	paymentIDs := imp.paymentInvoiceIDs()
	if len(paymentIDs) > 0 {
		invoices, err := u.importStore.LockPaymentInvoices(ctx, tx, paymentIDs)
		if err != nil {
			return fmt.Errorf("lock invoices: %w", err)
		}
		for _, invoice := range invoices {
			if invoice.CreditCardID != nil {
				cardIDs = append(cardIDs, *invoice.CreditCardID)
			}
		}
		sortIDs(cardIDs)
		cardIDs = slices.Compact(cardIDs)
	}

	var keys []domain.OccurrenceKey
	for _, line := range imp.lines {
		if line.hash != "" && !imp.existing[line.hash] && line.item.InvoicePayment == nil && line.item.RecurrenceID != nil {
			keys = append(keys, occurrenceKey(*line.item.RecurrenceID, line.date))
		}
	}

	walletIDs := []uuid.UUID{imp.walletID}
	if len(keys) > 0 {
		found, err := u.importStore.FindOccurrences(ctx, tx, keys)
		if err != nil {
			return fmt.Errorf("find recurrent occurrences: %w", err)
		}
		for _, m := range found {
			if m.RecurrentID == nil || m.Date == nil {
				continue
			}
			key := occurrenceKey(*m.RecurrentID, *m.Date)
			if _, ok := imp.occurrences[key]; !ok {
				imp.occurrences[key] = &occurrence{movement: m}
				if m.IsPaid && m.WalletID != nil {
					walletIDs = append(walletIDs, *m.WalletID)
				}
			}
		}
	}

	if len(cardIDs) > 0 {
		if err := u.importStore.LockCreditCards(ctx, tx, cardIDs); err != nil {
			return fmt.Errorf("lock credit cards: %w", err)
		}
	}

	sortIDs(walletIDs)
	walletIDs = slices.Compact(walletIDs)
	if len(paymentIDs) > 0 || len(walletIDs) > 1 {
		if err := u.importStore.LockWallets(ctx, tx, walletIDs); err != nil {
			return fmt.Errorf("lock wallets: %w", err)
		}
	}

	if u.limitsValidator != nil {
		limited, err := u.limitsValidator.MovementUsageLimited(ctx)
		if err != nil {
			return fmt.Errorf("check plan: %w", err)
		}
		imp.usage.limited = limited
	}

	return nil
}

func (u *StatementUseCase) applyStatementLine(
	ctx context.Context,
	tx *gorm.DB,
	imp *statementImport,
	index int,
	line statementLine,
) (bool, error) {
	if line.hash == "" {
		imp.result.Errors = append(imp.result.Errors, fmt.Sprintf("movement #%d: invalid date '%s'", index+1, line.item.Date))
		imp.result.Skipped++
		return false, nil
	}

	if imp.existing[line.hash] {
		imp.result.Skipped++
		imp.result.AlreadyImported++
		return false, nil
	}

	switch {
	case line.item.InvoicePayment != nil:
		return false, u.applyInvoicePayment(ctx, tx, imp, line)
	case line.item.RecurrenceID != nil:
		imp.applyRecurrence(line)
		return false, nil
	}

	if imp.usage.limited {
		if err := u.checkMovementUsage(ctx, tx, imp); err != nil {
			if !errors.Is(err, ErrMovementLimitReached) {
				return false, err
			}
			imp.result.Errors = append(imp.result.Errors, fmt.Sprintf("plan limit reached at movement #%d: %v", index+1, err))
			imp.result.LimitReached = true
			return true, nil
		}
	}

	imp.insert(imp.newMovement(line))
	imp.existing[line.hash] = true
	return false, nil
}

func (u *StatementUseCase) checkMovementUsage(ctx context.Context, tx *gorm.DB, imp *statementImport) error {
	if !imp.usage.loaded {
		count, err := u.importStore.CountMovementsInMonth(ctx, tx, imp.month.Year(), imp.month.Month())
		if err != nil {
			return fmt.Errorf("count movements: %w", err)
		}
		imp.usage.saved, imp.usage.loaded = count, true
	}
	return u.limitsValidator.CheckMovementUsage(imp.usage.saved + imp.usage.pending)
}

func (imp *statementImport) newMovement(line statementLine) domain.Movement {
	id, date, hash, walletID := uuid.New(), line.date, line.hash, imp.walletID
	categoryID := resolveCategoryID(line.item.CategoryID, line.item.Amount,
		uuid.MustParse(domain.UncategorizedCategoryID), uuid.MustParse(domain.UncategorizedIncomeCategoryID))

	return domain.Movement{
		ID:              &id,
		Description:     line.item.Description,
		Amount:          line.item.Amount,
		Date:            &date,
		WalletID:        &walletID,
		CategoryID:      &categoryID,
		SubCategoryID:   line.item.SubCategoryID,
		IsPaid:          true,
		IdempotencyHash: &hash,
		TypePayment:     resolveTypePayment(line.item.TypePayment),
	}
}

// Sem checagem de saldo insuficiente: o extrato registra o que o banco já fez.
func (imp *statementImport) insert(movement domain.Movement) *occurrence {
	created := &occurrence{movement: movement, pending: true}
	imp.inserts = append(imp.inserts, created)
	imp.wallets[imp.walletID] += movement.Amount
	if movement.Date.Year() == imp.month.Year() && movement.Date.Month() == imp.month.Month() {
		imp.usage.pending++
	}
	imp.result.Created++
	return created
}

func (imp *statementImport) applyRecurrence(line statementLine) {
	key := occurrenceKey(*line.item.RecurrenceID, line.date)
	linked := imp.newMovement(line)

	current, ok := imp.occurrences[key]
	if !ok {
		linked.RecurrentID = line.item.RecurrenceID
		linked.IsRecurrent = true
		imp.occurrences[key] = imp.insert(linked)
		return
	}

	// desfaz o efeito da ocorrência que já estava paga
	imp.wallets[imp.walletID] += linked.Amount
	if current.movement.IsPaid && current.movement.WalletID != nil {
		imp.wallets[*current.movement.WalletID] -= current.movement.Amount
	}

	current.movement.Description = linked.Description
	current.movement.Amount = linked.Amount
	current.movement.Date = linked.Date
	current.movement.WalletID = linked.WalletID
	current.movement.IdempotencyHash = linked.IdempotencyHash
	current.movement.IsPaid = true
	if !current.pending {
		imp.links[*current.movement.ID] = current.movement
	}
	imp.result.Created++
}

func (u *StatementUseCase) flushStatementImport(ctx context.Context, tx *gorm.DB, imp *statementImport) error {
	if len(imp.inserts) > 0 {
		movements := make(domain.MovementList, len(imp.inserts))
		for i, pending := range imp.inserts {
			movements[i] = pending.movement
			pending.pending = false
		}
		if err := u.importStore.InsertMovements(ctx, tx, movements); err != nil {
			return fmt.Errorf("add movements: %w", err)
		}
		imp.inserts = nil
	}
	if len(imp.links) > 0 {
		ids := make([]uuid.UUID, 0, len(imp.links))
		for id := range imp.links {
			ids = append(ids, id)
		}
		sortIDs(ids)
		links := make(domain.MovementList, len(ids))
		for i, id := range ids {
			links[i] = imp.links[id]
		}
		if err := u.importStore.UpdateStatementLinks(ctx, tx, links); err != nil {
			return fmt.Errorf("link movements: %w", err)
		}
		clear(imp.links)
	}
	if len(imp.wallets) > 0 {
		if err := u.importStore.AddWalletBalances(ctx, tx, imp.wallets); err != nil {
			return fmt.Errorf("update wallet balance: %w", err)
		}
		clear(imp.wallets)
	}
	return nil
}

func (u *StatementUseCase) applyInvoicePayment(ctx context.Context, tx *gorm.DB, imp *statementImport, line statementLine) error {
	if err := u.flushStatementImport(ctx, tx, imp); err != nil {
		return err
	}

	lineCtx, flushMetrics := metrics.WithDeferred(ctx)
	var (
		outcome invoicePaymentOutcome
		reason  string
	)
	err := u.importStore.Savepoint(lineCtx, tx, func(sp *gorm.DB) error {
		var err error
		outcome, reason, err = u.confirmInvoicePaymentLine(lineCtx, sp, line, imp.walletID)
		if err == nil && outcome == invoicePaymentRejected {
			return errPaymentRefused
		}
		return err
	})
	if err != nil && !errors.Is(err, errPaymentRefused) {
		return fmt.Errorf("register invoice payment: %w", err)
	}
	imp.usage.loaded, imp.usage.pending = false, 0

	switch outcome {
	case invoicePaymentCreated:
		flushMetrics()
		imp.existing[line.hash] = true
		imp.result.InvoicePaymentsCreated++
	case invoicePaymentDuplicate:
		imp.result.Skipped++
	case invoicePaymentRejected:
		imp.result.Errors = append(imp.result.Errors,
			fmt.Sprintf("Could not register '%s' as an invoice payment: %s (it was not imported as an expense)", line.item.Description, reason))
		imp.result.Skipped++
	}
	return nil
}

var errPaymentRefused = errors.New("invoice payment refused")

func (u *StatementUseCase) confirmInvoicePaymentLine(
	ctx context.Context,
	tx *gorm.DB,
	line statementLine,
	walletID uuid.UUID,
) (invoicePaymentOutcome, string, error) {
	link := line.item.InvoicePayment
	if u.paymentInvoices == nil || (link.Kind != domain.InvoicePaymentKindSettlement && link.Kind != domain.InvoicePaymentKindAdvance) {
		return invoicePaymentRejected, "invalid invoice payment kind", nil
	}
	invoices := u.paymentInvoices(tx)

	invoice, err := invoices.FindByID(ctx, link.InvoiceID)
	if errors.Is(err, repository.ErrInvoiceNotFound) || errors.Is(err, domain.ErrNotFound) {
		return invoicePaymentRejected, "invoice not found", nil
	}
	if err != nil {
		return invoicePaymentRejected, "", fmt.Errorf("find invoice: %w", err)
	}
	if invoice.IsPaid {
		return invoicePaymentRejected, "invoice is already paid", nil
	}

	amount := -line.item.Amount.Abs()
	date, hash := line.date, line.hash

	switch link.Kind {
	case domain.InvoicePaymentKindAdvance:
		if hasMatchingAdvancePayment(invoice.AdvancePayments, amount, date) {
			log.Debug("statement confirm: skipped invoice payment — advance already registered",
				log.String("invoice_id", link.InvoiceID.String()))
			return invoicePaymentDuplicate, "", nil
		}
		_, err = invoices.AdvancePayment(ctx, link.InvoiceID, AdvancePaymentInput{
			Amount:               amount,
			WalletID:             &walletID,
			PaymentDate:          &date,
			IdempotencyHash:      &hash,
			AllowNegativeBalance: true,
		})
	case domain.InvoicePaymentKindSettlement:
		_, err = invoices.PayInvoice(ctx, link.InvoiceID, PayInvoiceInput{
			WalletID:             walletID,
			PaymentDate:          &date,
			Amount:               &amount,
			IdempotencyHash:      &hash,
			AllowNegativeBalance: true,
		})
	}
	if err != nil {
		reason, refused := invoicePaymentRejectionReason(err)
		if !refused {
			return invoicePaymentRejected, "", err
		}
		return invoicePaymentRejected, reason, nil
	}

	return invoicePaymentCreated, "", nil
}
