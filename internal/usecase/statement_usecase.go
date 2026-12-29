package usecase

import (
	"context"
	"errors"
	"fmt"
	"personal-finance/internal/domain/money"
	"slices"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository/transaction"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/log"
	"personal-finance/pkg/metrics"

	"github.com/google/uuid"
)

const ClassificationConfidenceThreshold = 0.6

// --- Interfaces ---

type StatementVisionGateway interface {
	ExtractMovements(ctx context.Context, fileBytes []byte, mimeType, sourceType string) (domain.StatementExtractResult, error)
}

// StatementInvoiceUseCase é a interface estreita da InvoiceUseCase consumida pelo StatementUseCase.
type StatementInvoiceUseCase interface {
	FindUnpaid(ctx context.Context) ([]domain.Invoice, error)
	FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error)
	PayInvoice(ctx context.Context, id uuid.UUID, input PayInvoiceInput) (domain.Invoice, error)
	AdvancePayment(ctx context.Context, id uuid.UUID, input AdvancePaymentInput) (domain.Invoice, error)
}

type StatementInvoiceRepository interface {
	FindByMonthAndCreditCard(ctx context.Context, date time.Time, creditCardID uuid.UUID) (domain.Invoice, error)
}

type StatementCreditCardRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (domain.CreditCard, error)
}

type StatementPDFDecryptor interface {
	// Prepare returns plaintext-ready PDF bytes, decrypting in memory when needed.
	Prepare(ctx context.Context, fileBytes []byte, password string) ([]byte, error)
}

type StatementClassificationGateway interface {
	ClassifyMovements(ctx context.Context, movements []domain.ExtractedMovement, categories []domain.Category) ([]domain.CategorySuggestion, error)
}

type StatementMovementRepository interface {
	FindExistingHashes(ctx context.Context, userID string, hashes []string) (map[string]bool, error)
	FindRecentCategorizedByNormalizedDescription(ctx context.Context, normalizedDesc string) (*uuid.UUID, *uuid.UUID, error)
	FindInstallmentCandidatesByCreditCard(ctx context.Context, creditCardID uuid.UUID, totalInstallments int) (domain.MovementList, error)
	FindInvoicePaymentByInvoiceID(ctx context.Context, invoiceID uuid.UUID) (domain.Movement, error)
}

type StatementCategoryRepository interface {
	FindAll(ctx context.Context) ([]domain.Category, error)
}

// --- Use Case ---

type StatementUseCase struct {
	visionGateway         StatementVisionGateway
	classificationGateway StatementClassificationGateway
	movementRepo          StatementMovementRepository
	categoryRepo          StatementCategoryRepository
	limitsValidator       StatementPlanLimits
	pdfDecryptor          StatementPDFDecryptor
	invoiceUseCase        StatementInvoiceUseCase
	invoiceRepo           StatementInvoiceRepository
	creditCardRepo        StatementCreditCardRepository
	txManager             transaction.Manager
	importStore           StatementImportStore
	paymentInvoices       StatementPaymentInvoices
	lockWait              time.Duration
}

func NewStatementUseCase(
	visionGateway StatementVisionGateway,
	classificationGateway StatementClassificationGateway,
	movementRepo StatementMovementRepository,
	categoryRepo StatementCategoryRepository,
	limitsValidator StatementPlanLimits,
	pdfDecryptor StatementPDFDecryptor,
	invoiceUseCase StatementInvoiceUseCase,
	invoiceRepo StatementInvoiceRepository,
	creditCardRepo StatementCreditCardRepository,
	txManager transaction.Manager,
	importStore StatementImportStore,
	paymentInvoices StatementPaymentInvoices,
	options ...StatementOption,
) *StatementUseCase {
	u := &StatementUseCase{
		visionGateway:         visionGateway,
		classificationGateway: classificationGateway,
		movementRepo:          movementRepo,
		categoryRepo:          categoryRepo,
		limitsValidator:       limitsValidator,
		pdfDecryptor:          pdfDecryptor,
		invoiceUseCase:        invoiceUseCase,
		invoiceRepo:           invoiceRepo,
		creditCardRepo:        creditCardRepo,
		txManager:             txManager,
		importStore:           importStore,
		paymentInvoices:       paymentInvoices,
		lockWait:              defaultImportLockWait,
	}
	for _, option := range options {
		option(u)
	}
	return u
}

// Extract processes a file (PDF or image) and returns extracted movements without saving.
// For password-protected PDFs, password may carry the user-supplied open password.
// sourceType is the client's declared intent ("statement" | "invoice" | ""); empty means auto-detect.
//
// creditCardID é opcional e só é usado quando o documento é uma fatura: com ele a
// extração ganha os dois enriquecimentos da Fase 6 (marcação de competência futura
// e sugestão de vínculo de parcela), que dependem do fechamento e do histórico
// **daquele** cartão. Sem ele a extração se comporta exatamente como antes — o
// confirm-invoice, que sempre recebe o cartão, reaplica as regras defensivamente
// (AYD-004 §"Por que credit_card_id no /extract").
func (u *StatementUseCase) Extract(
	ctx context.Context,
	fileBytes []byte,
	mimeType, password, sourceType string,
	creditCardID *uuid.UUID,
) (domain.StatementExtractResult, error) {
	userID := authentication.UserIDFromContext(ctx)
	if userID == "" {
		return domain.StatementExtractResult{}, domain.ErrUnauthorized
	}

	// Validate file size
	if len(fileBytes) > domain.MaxStatementFileBytes {
		return domain.StatementExtractResult{}, domain.ErrStatementFileTooLarge
	}

	// Validate mime type
	if !isAllowedMimeType(mimeType) {
		return domain.StatementExtractResult{}, domain.WrapInvalidInput(
			domain.New("unsupported file type: must be PDF, JPEG, or PNG"),
			"validate file type",
		)
	}

	// Decrypt password-protected PDFs in memory before sending to the model.
	// Images pass through untouched.
	if mimeType == "application/pdf" && u.pdfDecryptor != nil {
		decrypted, err := u.pdfDecryptor.Prepare(ctx, fileBytes, password)
		if err != nil {
			return domain.StatementExtractResult{}, err
		}
		fileBytes = decrypted
	}

	// Call Gemini Vision — gateway selects prompt by sourceType.
	result, err := u.visionGateway.ExtractMovements(ctx, fileBytes, mimeType, sourceType)
	if err != nil {
		// Documentos ambíguos não são hard-fail: viram document_type=unknown + warning.
		if domain.Is(err, domain.ErrStatementNotAStatement) {
			return domain.StatementExtractResult{
				DocumentType: domain.DocUnknown,
				Confidence:   0,
				Warnings: []domain.ExtractWarning{
					{Type: domain.WarningLowConfidence},
				},
				Movements: []domain.ExtractedMovement{},
			}, nil
		}
		return domain.StatementExtractResult{}, fmt.Errorf("extract movements: %w", err)
	}

	// Reconcilia intenção do cliente com a detecção da IA.
	if result.IsDocumentTypeMismatch(sourceType) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{
			Type:     domain.WarningDocumentTypeMismatch,
			Expected: sourceType,
			Detected: string(result.DocumentType),
		})
	}

	// Confiança baixa → warning adicional.
	if result.IsLowConfidence(ClassificationConfidenceThreshold) && !result.HasWarning(domain.WarningLowConfidence) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{Type: domain.WarningLowConfidence})
	}

	u.ApplyImportRules(ctx, &result, creditCardID)

	metrics.IncBusiness(
		ctx, "biz_statement_imports_total", 1,
		metrics.String("mime_type", mimeType),
	)

	return result, nil
}

func (u *StatementUseCase) ApplyImportRules(ctx context.Context, result *domain.StatementExtractResult, creditCardID *uuid.UUID) {
	// Itens que não pertencem à fatura (camadas 2 e 3 do AYD-004): marca o
	// pagamento da fatura anterior e confere a soma contra o total declarado.
	mismatch := u.markItemsNotBelongingToInvoice(ctx, result, creditCardID)

	u.suggestInvoicePaymentMatches(ctx, result)

	// Enriquecimentos que dependem do cartão de destino (Fase 6): competência
	// futura e vínculo com séries de parcelas já registradas.
	u.enrichInvoiceExtraction(ctx, result, creditCardID)

	appendPossibleSignErrorWarning(result, mismatch)
}

func (u *StatementUseCase) SuggestCategoryFromHistory(ctx context.Context, description string) (*uuid.UUID, *uuid.UUID, error) {
	return u.movementRepo.FindRecentCategorizedByNormalizedDescription(ctx, domain.NormalizeDescription(description))
}

func (u *StatementUseCase) ImportHashes(ctx context.Context, scopeKey string, movements []domain.ExtractedMovement) ([]string, map[string]bool, error) {
	userID := authentication.UserIDFromContext(ctx)
	if userID == "" {
		return nil, nil, domain.ErrUnauthorized
	}
	_, hashes, existing, err := u.parseAndHashMovements(ctx, userID, movements, scopeKey)
	return hashes, existing, err
}

// markItemsNotBelongingToInvoice aplica as camadas 2 e 3 do AYD-004
//
// É no-op para extrato bancário: pagamento de fatura só é ruído dentro de fatura.
func (u *StatementUseCase) markItemsNotBelongingToInvoice(
	ctx context.Context,
	result *domain.StatementExtractResult,
	creditCardID *uuid.UUID,
) *totalMismatch {
	if result.DocumentType != domain.DocInvoice {
		return nil
	}

	paymentIdx := markInvoicePaymentLines(ctx, result.Movements, u.previousInvoicePaidAmount(ctx, result, creditCardID))

	var excluded int
	var advanceTotal money.Cents
	for _, i := range paymentIdx {
		switch result.Movements[i].ExclusionReason {
		case domain.ExclusionReasonAdvancePayment:
			advanceTotal += result.Movements[i].Amount
		default:
			excluded++
		}
	}

	if excluded > 0 && !result.HasWarning(domain.WarningInvoicePaymentExcluded) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{
			Type: domain.WarningInvoicePaymentExcluded,
		})
	}

	if advanceTotal > 0 && !result.HasWarning(domain.WarningAdvancePaymentDetected) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{
			Type:          domain.WarningAdvancePaymentDetected,
			Detected:      advanceTotal.Decimal(),
			DetectedCents: &advanceTotal,
		})
	}

	return appendTotalMismatchWarning(ctx, result)
}

// previousInvoicePaidAmount devolve, em módulo, quanto foi pago da fatura anterior à
// fatura importada, segundo os dados do app: o valor da quitação registrada, ou o
// restante dela se ainda não foi quitada. É a régua que separa a quitação da
// anterior dos adiantamentos desta (AYD-007).
//
// Devolve nil quando não há referência — sem cartão, sem fatura anterior no app ou
// com falha de leitura —, e aí toda linha de pagamento vira quitação. A leitura é
// uma comodidade da revisão e não pode derrubar a extração ("falhar suave").
func (u *StatementUseCase) previousInvoicePaidAmount(
	ctx context.Context,
	result *domain.StatementExtractResult,
	creditCardID *uuid.UUID,
) *money.Cents {
	if creditCardID == nil || u.creditCardRepo == nil || u.invoiceRepo == nil || !hasInvoicePaymentLine(result.Movements) {
		return nil
	}

	creditCard, err := u.creditCardRepo.FindByID(ctx, *creditCardID)
	if err != nil {
		log.WarnContext(ctx, "extract: cartão indisponível para classificar pagamentos de fatura",
			log.String("credit_card_id", creditCardID.String()),
			log.Err(err),
		)
		return nil
	}

	periodEnd, ok := domain.ResolveTargetInvoicePeriodEnd(creditCard, purchaseReferenceDates(result.Movements))
	if !ok {
		return nil
	}
	target := domain.BuildInvoice(creditCard, periodEnd)

	previous, err := u.invoiceRepo.FindByMonthAndCreditCard(ctx, target.PeriodStart.AddDate(0, 0, -1), *creditCardID)
	if err != nil || previous.ID == nil {
		log.InfoContext(ctx, "extract: fatura anterior não encontrada no app, pagamentos viram quitação",
			log.String("credit_card_id", creditCardID.String()),
			log.Err(err),
		)
		return nil
	}

	paid, err := u.paidAmountOf(ctx, previous)
	if err != nil {
		log.WarnContext(ctx, "extract: valor pago da fatura anterior indisponível",
			log.String("invoice_id", previous.ID.String()),
			log.Err(err),
		)
		return nil
	}

	log.InfoContext(ctx, "extract: valor pago da fatura anterior",
		log.String("invoice_id", previous.ID.String()),
		log.Bool("is_paid", previous.IsPaid),
		log.Float64("paid_amount", paid.Float()),
	)
	return &paid
}

func hasInvoicePaymentLine(movements []domain.ExtractedMovement) bool {
	for _, m := range movements {
		if domain.IsInvoicePaymentDescription(m.Description) {
			return true
		}
	}
	return false
}

// paidAmountOf devolve, em módulo, o valor efetivamente pago de uma fatura: a
// quitação registrada quando ela está paga, ou o restante (total − adiantamentos)
// quando ainda está aberta — o que o banco vai mostrar como pagamento dela.
func (u *StatementUseCase) paidAmountOf(ctx context.Context, invoice domain.Invoice) (money.Cents, error) {
	if invoice.IsPaid {
		payment, err := u.movementRepo.FindInvoicePaymentByInvoiceID(ctx, *invoice.ID)
		if err != nil {
			return 0, fmt.Errorf("find invoice payment: %w", err)
		}
		return payment.Amount.Abs(), nil
	}

	detailed, err := u.invoiceUseCase.FindByID(ctx, *invoice.ID)
	if err != nil {
		return 0, fmt.Errorf("find invoice: %w", err)
	}
	return detailed.RemainingAmount.Abs(), nil
}

func purchaseReferenceDates(movements []domain.ExtractedMovement) []time.Time {
	dates := make([]time.Time, 0, len(movements))
	for _, m := range movements {
		if m.Excluded || domain.IsInvoicePaymentDescription(m.Description) {
			continue
		}
		date, err := time.Parse("2006-01-02", m.Date)
		if err != nil {
			continue
		}
		dates = append(dates, date)
	}
	return dates
}

func markInvoicePaymentLines(
	ctx context.Context,
	movements []domain.ExtractedMovement,
	previousPaid *money.Cents,
) []int {
	var marked []int
	var amounts []money.Cents
	for i := range movements {
		if !domain.IsInvoicePaymentDescription(movements[i].Description) {
			continue
		}
		movements[i].Amount = movements[i].Amount.Abs()
		marked = append(marked, i)
		amounts = append(amounts, movements[i].Amount)
	}

	reasons := domain.ClassifyInvoicePaymentLines(amounts, previousPaid)
	for k, i := range marked {
		movements[i].Excluded = true
		movements[i].ExclusionReason = reasons[k]
		log.InfoContext(ctx, "extract: item marcado como pagamento de fatura",
			log.String("description", movements[i].Description),
			log.Float64("amount", movements[i].Amount.Float()),
			log.String("exclusion_reason", reasons[k]),
		)
	}
	return marked
}

// appendTotalMismatchWarning compara a soma dos itens que de fato pertencem à
//
// Compara **módulos**: o modelo é inconsistente no sinal do total (já devolveu
// "6035.06" positivo para uma fatura de itens negativos), e o que se quer checar
// aqui é se o conjunto de linhas extraídas está completo — não o sinal.
func appendTotalMismatchWarning(ctx context.Context, result *domain.StatementExtractResult) *totalMismatch {
	if result.InvoiceMeta == nil || result.InvoiceMeta.TotalAmount == nil {
		return nil
	}

	var sum money.Cents
	for _, m := range result.Movements {
		if m.Excluded && m.ExclusionReason != domain.ExclusionReasonAdvancePayment {
			continue
		}
		sum += m.Amount
	}

	declared := *result.InvoiceMeta.TotalAmount
	if domain.InvoiceTotalReconciles(sum, declared) {
		return nil
	}

	log.WarnContext(ctx, "extract: soma dos itens diverge do total da fatura",
		log.Float64("declared_total", declared.Float()),
		log.Float64("computed_sum", sum.Float()),
	)
	result.Warnings = append(result.Warnings, domain.ExtractWarning{
		Type:          domain.WarningTotalAmountMismatch,
		Expected:      declared.Decimal(),
		Detected:      sum.Decimal(),
		ExpectedCents: &declared,
		DetectedCents: &sum,
	})
	return &totalMismatch{sum: sum, declared: declared}
}

type totalMismatch struct {
	sum      money.Cents
	declared money.Cents
}

func appendPossibleSignErrorWarning(result *domain.StatementExtractResult, mismatch *totalMismatch) {
	if mismatch == nil {
		return
	}

	index, ok := domain.PossibleSignErrorIndex(result.Movements, mismatch.sum, mismatch.declared)
	if !ok {
		return
	}

	amount := result.Movements[index].Amount
	expected := -amount
	result.Warnings = append(result.Warnings, domain.ExtractWarning{
		Type:          domain.WarningPossibleSignError,
		MovementIndex: &index,
		Expected:      expected.Decimal(),
		Detected:      amount.Decimal(),
		ExpectedCents: &expected,
		DetectedCents: &amount,
	})
}

// enrichInvoiceExtraction aplica os enriquecimentos da Fase 6 sobre um resultado
// de extração de fatura: marca as parcelas de competência futura (caso A da
// AYD-004) e sugere o vínculo com séries de parcelas já registradas (caso B).
//
// É no-op sem cartão de destino ou fora de uma fatura: as duas regras dependem do
// fechamento e do histórico daquele cartão. Falha de leitura do cartão ou do
// histórico também é no-op — o enriquecimento é uma comodidade da revisão, não
// pode derrubar a extração (princípio 2, "falhar suave"); o confirm-invoice
// reaplica a regra de competência futura de qualquer forma.
func (u *StatementUseCase) enrichInvoiceExtraction(
	ctx context.Context,
	result *domain.StatementExtractResult,
	creditCardID *uuid.UUID,
) {
	if creditCardID == nil || result.DocumentType != domain.DocInvoice || u.creditCardRepo == nil {
		return
	}

	creditCard, err := u.creditCardRepo.FindByID(ctx, *creditCardID)
	if err != nil {
		log.WarnContext(ctx, "extract: enriquecimento de fatura ignorado — cartão não encontrado",
			log.String("credit_card_id", creditCardID.String()),
			log.Err(err),
		)
		return
	}

	if marked := markFutureInstallments(ctx, result.Movements, creditCard); marked > 0 &&
		!result.HasWarning(domain.WarningFutureInstallmentExcluded) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{
			Type: domain.WarningFutureInstallmentExcluded,
		})
	}

	if matched := u.suggestInstallmentMatches(ctx, result.Movements, *creditCardID); matched > 0 &&
		!result.HasWarning(domain.WarningInstallmentMatchFound) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{
			Type: domain.WarningInstallmentMatchFound,
		})
	}
}

// markFutureInstallments marca os itens cuja data ultrapassa o fim do período da
// fatura alvo: eles caem numa fatura seguinte e não são despesa desta (AYD-004,
// decisão 7). Regra determinística, sem decisão do usuário — e, como o pagamento
// da fatura anterior, **marca, nunca remove**: o item continua na lista, a UI o
// mostra desmarcado e o usuário pode reincluí-lo.
func markFutureInstallments(ctx context.Context, movements []domain.ExtractedMovement, creditCard domain.CreditCard) int {
	periodEnd, ok := domain.ResolveTargetInvoicePeriodEnd(creditCard, invoiceReferenceDates(movements))
	if !ok {
		return 0
	}

	var marked int
	for i := range movements {
		if movements[i].Excluded {
			continue
		}

		// Só item PARCELADO. Uma compra comum datada depois do fechamento pertence
		// à fatura seguinte e é parenteada corretamente pela resolução por data
		// (AYD-004 decisão 2, que cobre faturas que cruzam o fechamento) — marcá-la
		// aqui faria o usuário perdê-la. A decisão 7 fala de "parcelas de
		// competência futura", e o caso A da §"Três casos" é explícito no ponto.
		if movements[i].InstallmentNumber == nil || movements[i].TotalInstallments == nil {
			continue
		}

		date, err := time.Parse("2006-01-02", movements[i].Date)
		if err != nil || !date.After(periodEnd) {
			continue
		}

		movements[i].Excluded = true
		movements[i].ExclusionReason = domain.ExclusionReasonFutureInstallment
		marked++
		log.InfoContext(ctx, "extract: item marcado como parcela de competência futura",
			log.String("description", movements[i].Description),
			log.String("date", movements[i].Date),
		)
	}

	return marked
}

// invoiceReferenceDates devolve as datas dos itens que ainda concorrem a pertencer
// à fatura. Itens já marcados (o pagamento da fatura anterior) ficam de fora: eles
// costumam ser datados perto do vencimento, e deixá-los votar deslocaria o período
// alvo.
func invoiceReferenceDates(movements []domain.ExtractedMovement) []time.Time {
	dates := make([]time.Time, 0, len(movements))
	for _, m := range movements {
		if m.Excluded {
			continue
		}
		date, err := time.Parse("2006-01-02", m.Date)
		if err != nil {
			continue
		}
		dates = append(dates, date)
	}
	return dates
}

// suggestInstallmentMatches procura, para cada item parcelado, a série já
// registrada no cartão que corresponde a ele (AYD-004 §"Parcelas já registradas
// no app"). Confiança alta vem **pré-vinculada** (installment_group_id
// preenchido); média vem só como sugestão, para a UI aceitar num toque.
func (u *StatementUseCase) suggestInstallmentMatches(
	ctx context.Context,
	movements []domain.ExtractedMovement,
	creditCardID uuid.UUID,
) int {
	// Uma consulta por total de parcelas distinto, reaproveitada entre os itens:
	// uma fatura com 20 parcelamentos de 12x não faz 20 idas ao banco.
	candidatesByTotal := make(map[int]domain.MovementList)

	var matched int
	for i := range movements {
		item := movements[i]
		if item.Excluded || item.InstallmentNumber == nil || item.TotalInstallments == nil {
			continue
		}

		candidates, cached := candidatesByTotal[*item.TotalInstallments]
		if !cached {
			found, err := u.movementRepo.FindInstallmentCandidatesByCreditCard(ctx, creditCardID, *item.TotalInstallments)
			if err != nil {
				log.WarnContext(ctx, "extract: busca de parcelas já registradas falhou",
					log.String("credit_card_id", creditCardID.String()),
					log.Err(err),
				)
				return matched
			}
			candidates = found
			candidatesByTotal[*item.TotalInstallments] = candidates
		}

		match, confidence := bestInstallmentMatch(item, candidates)
		if match == nil {
			continue
		}

		movements[i].InstallmentMatch = match
		if confidence >= domain.InstallmentMatchConfidenceHigh {
			// Pré-aplicar em vez de perguntar: numa fatura de 70+ itens um modal
			// por parcela mata a revisão, e a UI desvincula num toque.
			movements[i].InstallmentGroupID = &match.InstallmentGroupID
		}
		matched++
	}

	return matched
}

// bestInstallmentMatch escolhe, entre as parcelas candidatas, a de maior confiança.
// Devolve nil quando nenhuma alcança sequer a confiança média.
func bestInstallmentMatch(item domain.ExtractedMovement, candidates domain.MovementList) (*domain.InstallmentMatch, float64) {
	var (
		best           domain.Movement
		bestConfidence = domain.InstallmentMatchConfidenceNone
	)
	for _, candidate := range candidates {
		confidence := domain.InstallmentMatchConfidence(item, candidate)
		if confidence > bestConfidence {
			best, bestConfidence = candidate, confidence
		}
	}

	if bestConfidence == domain.InstallmentMatchConfidenceNone || best.ID == nil {
		return nil, domain.InstallmentMatchConfidenceNone
	}

	return &domain.InstallmentMatch{
		InstallmentGroupID: *best.CreditCardInfo.InstallmentGroupID,
		MovementID:         *best.ID,
		Description:        best.Description,
		InstallmentNumber:  *best.CreditCardInfo.InstallmentNumber,
		TotalInstallments:  *best.CreditCardInfo.TotalInstallments,
		Amount:             best.Amount,
		Confidence:         bestConfidence,
	}, bestConfidence
}

// parseAndHashMovements converte as datas dos movimentos de string para time.Time,
// calcula os hashes de idempotência escopados por scopeKey e busca no repositório quais já existem.
func (u *StatementUseCase) parseAndHashMovements(
	ctx context.Context,
	userID string,
	movements []domain.ExtractedMovement,
	scopeKey string,
) ([]time.Time, []string, map[string]bool, error) {
	dates := make([]time.Time, len(movements))
	hashes := make([]string, len(movements))

	amounts := make([]money.Cents, len(movements))
	descriptions := make([]string, len(movements))
	valid := make([]bool, len(movements))
	for i, m := range movements {
		date, err := time.Parse("2006-01-02", m.Date)
		if err != nil {
			// data ilegível: hash vazio, o item é pulado
			continue
		}
		dates[i], valid[i] = date, true
		amounts[i], descriptions[i] = m.Amount, m.Description
	}
	hashes = hashValidLines(userID, scopeKey, dates, amounts, descriptions, valid)

	existingHashes, err := u.movementRepo.FindExistingHashes(ctx, userID, nonEmpty(hashes))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("find existing hashes: %w", err)
	}

	return dates, hashes, existingHashes, nil
}

func (u *StatementUseCase) Classify(ctx context.Context, input domain.StatementClassifyInput) (domain.StatementClassifyResult, error) {
	userID := authentication.UserIDFromContext(ctx)
	if userID == "" {
		return domain.StatementClassifyResult{}, domain.ErrUnauthorized
	}

	if len(input.Movements) == 0 {
		return domain.StatementClassifyResult{}, domain.WrapInvalidInput(
			domain.New("no movements to classify"),
			"validate input",
		)
	}

	switch input.SourceType {
	case "", domain.DocStatement, domain.DocInvoice:
	default:
		return domain.StatementClassifyResult{}, domain.WrapInvalidInput(
			domain.New("source_type must be statement or invoice"),
			"validate input",
		)
	}

	categories, err := u.categoryRepo.FindAll(ctx)
	if err != nil {
		return domain.StatementClassifyResult{}, fmt.Errorf("fetch categories: %w", err)
	}

	suggestions := make([]domain.CategorySuggestion, len(input.Movements))
	var needsAI []int

	// Phase 1: history lookup (free, zero LLM calls)
	for i, m := range input.Movements {
		catID, subCatID, err := u.SuggestCategoryFromHistory(ctx, m.Description)
		if err != nil {
			needsAI = append(needsAI, i)
			continue
		}

		if catID != nil && allowsCategory(input.SourceType, m.Amount, catID, categories) {
			suggestions[i] = domain.CategorySuggestion{
				Description:   m.Description,
				CategoryID:    catID,
				SubCategoryID: subCatID,
				Confidence:    1.0,
				Source:        "history",
			}
		} else {
			needsAI = append(needsAI, i)
		}
	}

	// Phase 2: batch LLM call for unmatched movements
	if len(needsAI) > 0 {
		toClassify := make([]domain.ExtractedMovement, len(needsAI))
		for j, idx := range needsAI {
			toClassify[j] = input.Movements[idx]
		}

		aiSuggestions, err := u.classificationGateway.ClassifyMovements(ctx, toClassify, offeredCategories(input.SourceType, categories))
		if err != nil {
			// Non-fatal: return what we have from history, AI slots remain zero-value
			return domain.StatementClassifyResult{Suggestions: suggestions}, nil
		}

		for j, idx := range needsAI {
			if j < len(aiSuggestions) {
				suggestions[idx] = compatibleSuggestion(input.SourceType, input.Movements[idx], aiSuggestions[j], categories)
			}
		}
	}

	return domain.StatementClassifyResult{Suggestions: suggestions}, nil
}

func allowsCategory(sourceType domain.DocumentType, amount money.Cents, categoryID *uuid.UUID, categories []domain.Category) bool {
	if sourceType == "" {
		return true
	}
	if categoryID == nil {
		return false
	}
	isIncome := sourceType == domain.DocStatement && amount > 0
	return slices.ContainsFunc(categories, func(c domain.Category) bool {
		return c.ID != nil && *c.ID == *categoryID && c.IsIncome == isIncome
	})
}

func offeredCategories(sourceType domain.DocumentType, categories []domain.Category) []domain.Category {
	if sourceType != domain.DocInvoice {
		return categories
	}
	return slices.DeleteFunc(slices.Clone(categories), func(c domain.Category) bool { return c.IsIncome })
}

func compatibleSuggestion(
	sourceType domain.DocumentType,
	movement domain.ExtractedMovement,
	suggestion domain.CategorySuggestion,
	categories []domain.Category,
) domain.CategorySuggestion {
	if allowsCategory(sourceType, movement.Amount, suggestion.CategoryID, categories) {
		return suggestion
	}
	return domain.CategorySuggestion{Description: movement.Description, Source: "ai"}
}

func hashValidLines(userID, scopeKey string, dates []time.Time, amounts []money.Cents, descriptions []string, valid []bool) []string {
	hashes := make([]string, len(dates))
	ordinals := domain.IdenticalLineOrdinals(dates, amounts, descriptions)
	for i := range dates {
		if valid[i] {
			hashes[i] = domain.ComputeIdempotencyHashWithOrdinal(userID, scopeKey, dates[i], amounts[i], descriptions[i], ordinals[i])
		}
	}
	return hashes
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func resolveCategoryID(provided *uuid.UUID, amount money.Cents, expenseFallbackID, incomeFallbackID uuid.UUID) uuid.UUID {
	if provided != nil {
		return *provided
	}
	if amount > 0 {
		return incomeFallbackID
	}
	return expenseFallbackID
}

func resolveTypePayment(extracted domain.TypePayment) domain.TypePayment {
	switch extracted {
	case domain.TypePaymentPix, domain.TypePaymentDebit, domain.TypePaymentTED, domain.TypePaymentDOC:
		return extracted
	default:
		return domain.TypePaymentDebit
	}
}

func isAllowedMimeType(mimeType string) bool {
	switch mimeType {
	case "application/pdf", "image/jpeg", "image/png":
		return true
	}
	return false
}

func (u *StatementUseCase) suggestInvoicePaymentMatches(ctx context.Context, result *domain.StatementExtractResult) {
	if result.DocumentType != domain.DocStatement || u.invoiceUseCase == nil || len(result.Movements) == 0 {
		return
	}

	invoices, err := u.invoiceUseCase.FindUnpaid(ctx)
	if err != nil {
		log.WarnContext(ctx, "extract: vínculo de pagamento de fatura ignorado — faturas indisponíveis", log.Err(err))
		return
	}

	open := make([]domain.OpenInvoiceForPayment, 0, len(invoices))
	for _, invoice := range invoices {
		if invoice.ID == nil || invoice.CreditCardID == nil {
			continue
		}
		open = append(open, domain.OpenInvoiceForPayment{
			InvoiceID:       *invoice.ID,
			CreditCardID:    *invoice.CreditCardID,
			CreditCardName:  invoice.CreditCard.Name,
			DueDate:         invoice.DueDate,
			RemainingAmount: invoice.RemainingAmount,
		})
	}
	if len(open) == 0 {
		return
	}

	var matched int
	for i := range result.Movements {
		match := domain.SuggestInvoicePaymentMatch(result.Movements[i], open)
		if match == nil {
			continue
		}
		result.Movements[i].InvoicePaymentMatch = match
		if match.IsDecisionHighConfidence() {
			result.Movements[i].InvoicePayment = &domain.InvoicePaymentLink{InvoiceID: match.InvoiceID, Kind: match.Kind}
		}
		matched++
	}

	if matched > 0 && !result.HasWarning(domain.WarningInvoicePaymentMatchFound) {
		result.Warnings = append(result.Warnings, domain.ExtractWarning{Type: domain.WarningInvoicePaymentMatchFound})
	}
}

type invoicePaymentOutcome int

const (
	invoicePaymentCreated invoicePaymentOutcome = iota
	invoicePaymentDuplicate
	invoicePaymentRejected
)

func invoicePaymentRejectionReason(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrAdvancePaymentSettlesInvoice):
		return "the amount is not lower than the invoice remaining amount", true
	case errors.Is(err, ErrAdvancePaymentAfterDueDate):
		return "the payment date is after the invoice due date", true
	case errors.Is(err, domain.ErrInvalidInput), errors.Is(err, ErrInvalidAdvancePaymentAmount):
		return "the amount is not valid for this invoice", true
	case errors.Is(err, ErrAdvanceInvoiceAlreadyPaid), errors.Is(err, ErrInvoiceAlreadyPaid):
		return "invoice is already paid", true
	default:
		return "", false
	}
}

func hasMatchingAdvancePayment(advances []domain.InvoiceAdvancePayment, amount money.Cents, date time.Time) bool {
	for _, advance := range advances {
		if (advance.Amount - amount).Abs() > domain.InvoiceTotalTolerance {
			continue
		}
		diff := advance.PaymentDate.Sub(date)
		if diff < 0 {
			diff = -diff
		}
		if diff <= time.Duration(domain.InvoicePaymentAdvanceDedupDays)*24*time.Hour {
			return true
		}
	}
	return false
}
