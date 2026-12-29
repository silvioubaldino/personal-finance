package usecase

import (
	"context"
	"personal-finance/internal/domain/money"
	"testing"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/plataform/authentication"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func mustParseDate(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func newStatementUseCase(
	visionGw *MockStatementVisionGateway,
	classGw *MockStatementClassificationGateway,
	movRepo *MockStatementMovementRepository,
	catRepo *MockStatementCategoryRepository,
) *StatementUseCase {
	return NewStatementUseCase(visionGw, classGw, movRepo, catRepo, nil, nil, nil, nil, nil, nil, nil, nil)
}

func newStatementUseCaseWithInvoice(
	visionGw *MockStatementVisionGateway,
	classGw *MockStatementClassificationGateway,
	movRepo *MockStatementMovementRepository,
	catRepo *MockStatementCategoryRepository,
	invoiceUC *MockStatementInvoiceUseCase,
	invoiceRepo *MockInvoiceRepository,
	ccRepo *MockStatementCreditCardRepository,
) *StatementUseCase {
	return NewStatementUseCase(visionGw, classGw, movRepo, catRepo, nil, nil, invoiceUC, invoiceRepo, ccRepo, nil, nil, nil)
}

func authedCtx() context.Context {
	return context.WithValue(context.Background(), authentication.UserID, "user-123")
}

// --- Classify ---

func TestStatementUseCase_Classify(t *testing.T) {
	catID := uuid.New()
	subCatID := uuid.New()

	categories := []domain.Category{
		{ID: &catID, Description: "Supermercado"},
	}

	movements := []domain.ExtractedMovement{
		{Description: "SUPERMERCADO BOM PRECO", Amount: -15000, Date: "2024-01-15"},
		{Description: "SPOTIFY", Amount: -2990, Date: "2024-01-15"},
	}

	tests := map[string]struct {
		mockSetup       func(*MockStatementClassificationGateway, *MockStatementMovementRepository, *MockStatementCategoryRepository)
		expectedSources []string
		expectedCatIDs  []*uuid.UUID
		expectError     bool
	}{
		"all movements matched by history": {
			mockSetup: func(classGw *MockStatementClassificationGateway, movRepo *MockStatementMovementRepository, catRepo *MockStatementCategoryRepository) {
				catRepo.On("FindAll").Return(categories, nil)
				// both movements match history
				movRepo.On("FindRecentCategorizedByNormalizedDescription", "supermercado bom preco").
					Return(catID, subCatID, nil)
				movRepo.On("FindRecentCategorizedByNormalizedDescription", "spotify").
					Return(catID, uuid.UUID{}, nil)
				// classGw should NOT be called
			},
			expectedSources: []string{"history", "history"},
			expectedCatIDs:  []*uuid.UUID{&catID, &catID},
		},
		"all movements need AI classification": {
			mockSetup: func(classGw *MockStatementClassificationGateway, movRepo *MockStatementMovementRepository, catRepo *MockStatementCategoryRepository) {
				catRepo.On("FindAll").Return(categories, nil)
				movRepo.On("FindRecentCategorizedByNormalizedDescription", mock.Anything).
					Return(nil, nil, nil)
				classGw.On("ClassifyMovements", movements, categories).
					Return([]domain.CategorySuggestion{
						{Description: movements[0].Description, CategoryID: &catID, Confidence: 0.9, Source: "ai"},
						{Description: movements[1].Description, CategoryID: &catID, Confidence: 0.75, Source: "ai"},
					}, nil)
			},
			expectedSources: []string{"ai", "ai"},
			expectedCatIDs:  []*uuid.UUID{&catID, &catID},
		},
		"mixed: one history hit, one AI": {
			mockSetup: func(classGw *MockStatementClassificationGateway, movRepo *MockStatementMovementRepository, catRepo *MockStatementCategoryRepository) {
				catRepo.On("FindAll").Return(categories, nil)
				movRepo.On("FindRecentCategorizedByNormalizedDescription", "supermercado bom preco").
					Return(catID, subCatID, nil)
				movRepo.On("FindRecentCategorizedByNormalizedDescription", "spotify").
					Return(nil, nil, nil)
				classGw.On("ClassifyMovements", []domain.ExtractedMovement{movements[1]}, categories).
					Return([]domain.CategorySuggestion{
						{Description: movements[1].Description, CategoryID: &catID, Confidence: 0.8, Source: "ai"},
					}, nil)
			},
			expectedSources: []string{"history", "ai"},
			expectedCatIDs:  []*uuid.UUID{&catID, &catID},
		},
		"empty movements returns error": {
			mockSetup: func(classGw *MockStatementClassificationGateway, movRepo *MockStatementMovementRepository, catRepo *MockStatementCategoryRepository) {
			},
			expectError: true,
		},
		"unauthenticated context returns error": {
			mockSetup: func(classGw *MockStatementClassificationGateway, movRepo *MockStatementMovementRepository, catRepo *MockStatementCategoryRepository) {
			},
			expectError: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			visionGw := &MockStatementVisionGateway{}
			classGw := &MockStatementClassificationGateway{}
			movRepo := &MockStatementMovementRepository{}
			catRepo := &MockStatementCategoryRepository{}

			tc.mockSetup(classGw, movRepo, catRepo)

			uc := newStatementUseCase(visionGw, classGw, movRepo, catRepo)

			var input domain.StatementClassifyInput
			var ctx context.Context

			switch name {
			case "empty movements returns error":
				ctx = authedCtx()
				input = domain.StatementClassifyInput{Movements: []domain.ExtractedMovement{}}
			case "unauthenticated context returns error":
				ctx = context.Background()
				input = domain.StatementClassifyInput{Movements: movements}
			default:
				ctx = authedCtx()
				input = domain.StatementClassifyInput{Movements: movements}
			}

			result, err := uc.Classify(ctx, input)

			if tc.expectError {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Len(t, result.Suggestions, len(movements))

			for i, s := range result.Suggestions {
				assert.Equal(t, tc.expectedSources[i], s.Source)
				assert.Equal(t, tc.expectedCatIDs[i], s.CategoryID)
			}

			classGw.AssertExpectations(t)
			movRepo.AssertExpectations(t)
			catRepo.AssertExpectations(t)
		})
	}
}

// --- Extract ---

func TestStatementUseCase_Extract(t *testing.T) {
	rawBytes := []byte("raw-file-bytes")
	decryptedBytes := []byte("decrypted-bytes")
	extracted := domain.StatementExtractResult{
		Movements: []domain.ExtractedMovement{{Description: "PIX", Amount: -1000, Date: "2024-01-15"}},
	}

	t.Run("pdf is decrypted before extraction", func(t *testing.T) {
		visionGw := &MockStatementVisionGateway{}
		decryptor := &MockStatementPDFDecryptor{}

		decryptor.On("Prepare", rawBytes, "s3cret").Return(decryptedBytes, nil)
		visionGw.On("ExtractMovements", decryptedBytes, "application/pdf", "").Return(extracted, nil)

		uc := NewStatementUseCase(visionGw, &MockStatementClassificationGateway{},
			&MockStatementMovementRepository{}, &MockStatementCategoryRepository{}, nil, decryptor, nil, nil, nil, nil, nil, nil)

		result, err := uc.Extract(authedCtx(), rawBytes, "application/pdf", "s3cret", "", nil)

		assert.NoError(t, err)
		assert.Equal(t, extracted, result)
		decryptor.AssertExpectations(t)
		visionGw.AssertExpectations(t)
	})

	t.Run("image skips decryption", func(t *testing.T) {
		visionGw := &MockStatementVisionGateway{}
		decryptor := &MockStatementPDFDecryptor{}

		visionGw.On("ExtractMovements", rawBytes, "image/png", "").Return(extracted, nil)

		uc := NewStatementUseCase(visionGw, &MockStatementClassificationGateway{},
			&MockStatementMovementRepository{}, &MockStatementCategoryRepository{}, nil, decryptor, nil, nil, nil, nil, nil, nil)

		result, err := uc.Extract(authedCtx(), rawBytes, "image/png", "", "", nil)

		assert.NoError(t, err)
		assert.Equal(t, extracted, result)
		decryptor.AssertNotCalled(t, "Prepare", mock.Anything, mock.Anything)
		visionGw.AssertExpectations(t)
	})

	for name, prepErr := range map[string]error{
		"password required propagates without calling vision": domain.ErrStatementPasswordRequired,
		"wrong password propagates without calling vision":    domain.ErrStatementWrongPassword,
	} {
		t.Run(name, func(t *testing.T) {
			visionGw := &MockStatementVisionGateway{}
			decryptor := &MockStatementPDFDecryptor{}

			decryptor.On("Prepare", rawBytes, "").Return([]byte(nil), prepErr)

			uc := NewStatementUseCase(visionGw, &MockStatementClassificationGateway{},
				&MockStatementMovementRepository{}, &MockStatementCategoryRepository{}, nil, decryptor, nil, nil, nil, nil, nil, nil)

			_, err := uc.Extract(authedCtx(), rawBytes, "application/pdf", "", "", nil)

			assert.ErrorIs(t, err, prepErr)
			decryptor.AssertExpectations(t)
			visionGw.AssertNotCalled(t, "ExtractMovements", mock.Anything, mock.Anything)
		})
	}
}

// --- Confirm ---

func TestStatementUseCase_Confirm(t *testing.T) {
	walletID := uuid.New()
	catID := uuid.New()
	uncategorizedID := uuid.MustParse(domain.UncategorizedCategoryID)
	uncategorizedIncomeID := uuid.MustParse(domain.UncategorizedIncomeCategoryID)
	recurrenceID := uuid.New()

	line := func(description string, amount money.Cents, category *uuid.UUID) domain.ExtractedMovement {
		return domain.ExtractedMovement{Description: description, Amount: amount, Date: "2024-01-15", CategoryID: category}
	}
	recurrent := line("ALUGUEL RECEBIDO", 120000, nil)
	recurrent.RecurrenceID = &recurrenceID
	duplicateHash := domain.ComputeIdempotencyHash("user-123", walletID.String(), mustParseDate("2024-01-15"), -5000, "DUPLICATE")

	tests := map[string]struct {
		movements        []domain.ExtractedMovement
		existing         map[string]bool
		expectedCategory uuid.UUID
		expectedCreated  int
		expectedSkipped  int
		expectError      bool
	}{
		"saves movement with provided category_id": {
			movements:        []domain.ExtractedMovement{line("SUPERMERCADO", -10000, &catID)},
			expectedCategory: catID, expectedCreated: 1,
		},
		"saves movement as uncategorized when category_id is nil": {
			movements:        []domain.ExtractedMovement{line("SPOTIFY", -3000, nil)},
			expectedCategory: uncategorizedID, expectedCreated: 1,
		},
		"saves income as uncategorized income when category_id is nil": {
			movements:        []domain.ExtractedMovement{line("DINHEIRO RETIRADO EMERGENCIA", 39500, nil)},
			expectedCategory: uncategorizedIncomeID, expectedCreated: 1,
		},
		"saves zero amount in the expense fallback": {
			movements:        []domain.ExtractedMovement{line("ESTORNO", 0, nil)},
			expectedCategory: uncategorizedID, expectedCreated: 1,
		},
		"provided category_id prevails over the income fallback": {
			movements:        []domain.ExtractedMovement{line("RENDIMENTO", 50000, &catID)},
			expectedCategory: catID, expectedCreated: 1,
		},
		"recurrent income without existing movement uses the income fallback": {
			movements:        []domain.ExtractedMovement{recurrent},
			expectedCategory: uncategorizedIncomeID, expectedCreated: 1,
		},
		"skips duplicate movement": {
			movements:       []domain.ExtractedMovement{line("DUPLICATE", -5000, nil)},
			existing:        map[string]bool{duplicateHash: true},
			expectedSkipped: 1,
		},
		"empty movements returns error": {
			movements:   []domain.ExtractedMovement{},
			expectError: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := &fakeImportStore{existing: tc.existing}
			uc := newConfirmUseCase(store, nil, nil)

			result, err := uc.Confirm(authedCtx(), domain.StatementConfirmInput{WalletID: walletID, Movements: tc.movements})

			if tc.expectError {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expectedCreated, result.Created)
			assert.Equal(t, tc.expectedSkipped, result.Skipped)
			assert.Equal(t, tc.expectedSkipped, result.AlreadyImported)
			require.Len(t, store.movements, tc.expectedCreated)
			if tc.expectedCreated > 0 {
				assert.Equal(t, &tc.expectedCategory, store.movements[0].CategoryID)
			}
		})
	}
}

func TestResolveCategoryID(t *testing.T) {
	expenseFallbackID := uuid.MustParse(domain.UncategorizedCategoryID)
	incomeFallbackID := uuid.MustParse(domain.UncategorizedIncomeCategoryID)
	chosenID := uuid.New()

	tests := map[string]struct {
		provided *uuid.UUID
		amount   money.Cents
		expected uuid.UUID
	}{
		"provided category wins over positive amount": {provided: &chosenID, amount: 10000, expected: chosenID},
		"provided category wins over negative amount": {provided: &chosenID, amount: -10000, expected: chosenID},
		"positive amount falls back to income":        {amount: 10000, expected: incomeFallbackID},
		"negative amount falls back to expense":       {amount: -10000, expected: expenseFallbackID},
		"zero amount falls back to expense":           {amount: 0, expected: expenseFallbackID},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := resolveCategoryID(tc.provided, tc.amount, expenseFallbackID, incomeFallbackID)

			assert.Equal(t, tc.expected, got)
		})
	}
}

// --- Extract (new source_type / warning behavior) ---

func TestStatementUseCase_Extract_SourceType(t *testing.T) {
	type (
		input struct {
			sourceType string
		}
		expected struct {
			docType  domain.DocumentType
			warnType string
			err      error
		}
	)

	invoiceResult := domain.StatementExtractResult{
		DocumentType: domain.DocInvoice,
		Confidence:   0.95,
		Movements: []domain.ExtractedMovement{
			{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -12000, TypePayment: "credit_card"},
		},
	}

	statementResult := domain.StatementExtractResult{
		DocumentType: domain.DocStatement,
		Confidence:   0.92,
		Movements: []domain.ExtractedMovement{
			{Date: "2026-05-12", Description: "PIX FULANO", Amount: -15000, TypePayment: "pix"},
		},
	}

	rawBytes := []byte("file-bytes")

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(*MockStatementVisionGateway)
		// expected
		expected expected
	}{
		"should return invoice document_type when source_type=invoice and IA agrees": {
			input: input{sourceType: "invoice"},
			mockSetup: func(gw *MockStatementVisionGateway) {
				gw.On("ExtractMovements", rawBytes, "image/png", "invoice").Return(invoiceResult, nil)
			},
			expected: expected{
				docType:  domain.DocInvoice,
				warnType: "",
				err:      nil,
			},
		},
		"should add document_type_mismatch warning when source_type=invoice but IA detects statement": {
			input: input{sourceType: "invoice"},
			mockSetup: func(gw *MockStatementVisionGateway) {
				gw.On("ExtractMovements", rawBytes, "image/png", "invoice").Return(statementResult, nil)
			},
			expected: expected{
				docType:  domain.DocStatement,
				warnType: "document_type_mismatch",
				err:      nil,
			},
		},
		"should return detected type when source_type is absent (auto-detect)": {
			input: input{sourceType: ""},
			mockSetup: func(gw *MockStatementVisionGateway) {
				gw.On("ExtractMovements", rawBytes, "image/png", "").Return(invoiceResult, nil)
			},
			expected: expected{
				docType:  domain.DocInvoice,
				warnType: "",
				err:      nil,
			},
		},
		"should return document_type=unknown with low_confidence warning when gateway returns ErrStatementNotAStatement": {
			input: input{sourceType: ""},
			mockSetup: func(gw *MockStatementVisionGateway) {
				gw.On("ExtractMovements", rawBytes, "image/png", "").Return(domain.StatementExtractResult{}, domain.ErrStatementNotAStatement)
			},
			expected: expected{
				docType:  domain.DocUnknown,
				warnType: "low_confidence",
				err:      nil,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				visionGw = &MockStatementVisionGateway{}
				classGw  = &MockStatementClassificationGateway{}
				movRepo  = &MockStatementMovementRepository{}
				catRepo  = &MockStatementCategoryRepository{}
				uc       = newStatementUseCase(visionGw, classGw, movRepo, catRepo)
			)
			defer visionGw.AssertExpectations(t)
			tc.mockSetup(visionGw)

			// Act
			result, err := uc.Extract(authedCtx(), rawBytes, "image/png", "", tc.input.sourceType, nil)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.docType, result.DocumentType)
			if tc.expected.warnType != "" {
				found := false
				for _, w := range result.Warnings {
					if w.Type == tc.expected.warnType {
						found = true
						break
					}
				}
				assert.True(t, found, "expected warning type %q not found in %v", tc.expected.warnType, result.Warnings)
			}
		})
	}
}

// --- Itens que não pertencem à fatura (AYD-004) ---

func TestStatementUseCase_Extract_ItemsNotBelongingToInvoice(t *testing.T) {
	type (
		input struct {
			gatewayResult domain.StatementExtractResult
		}
		expected struct {
			excludedDescriptions []string
			warnTypes            []string
			mismatchExpected     string
			mismatchDetected     string
		}
	)

	total := money.Cents(-603506)
	positiveTotal := money.Cents(603506)
	wrongTotal := money.Cents(-999999)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should mark the payment line and warn, leaving it in the list": {
			input: input{gatewayResult: domain.StatementExtractResult{
				DocumentType: domain.DocInvoice,
				Confidence:   0.95,
				Movements: []domain.ExtractedMovement{
					{Date: "2026-07-03", Description: "MERCADINHO PIRATININGA", Amount: -9265},
					{Date: "2026-07-07", Description: "PAGAMENTO ON LINE", Amount: -521259},
				},
			}},
			expected: expected{
				excludedDescriptions: []string{"PAGAMENTO ON LINE"},
				warnTypes:            []string{domain.WarningInvoicePaymentExcluded},
			},
		},
		"should not warn about the total when the remaining items match it": {
			input: input{gatewayResult: domain.StatementExtractResult{
				DocumentType: domain.DocInvoice,
				Confidence:   0.95,
				InvoiceMeta:  &domain.InvoiceMeta{TotalAmount: &total},
				Movements: []domain.ExtractedMovement{
					{Date: "2026-07-03", Description: "COMPRA A", Amount: -603506},
					{Date: "2026-07-07", Description: "PAGAMENTO ON LINE", Amount: -521259},
				},
			}},
			expected: expected{
				excludedDescriptions: []string{"PAGAMENTO ON LINE"},
				warnTypes:            []string{domain.WarningInvoicePaymentExcluded},
			},
		},
		"should compare magnitudes when the model reports the total with the opposite sign": {
			input: input{gatewayResult: domain.StatementExtractResult{
				DocumentType: domain.DocInvoice,
				Confidence:   0.95,
				InvoiceMeta:  &domain.InvoiceMeta{TotalAmount: &positiveTotal},
				Movements: []domain.ExtractedMovement{
					{Date: "2026-07-03", Description: "COMPRA A", Amount: -603506},
				},
			}},
			expected: expected{},
		},
		"should warn when the sum diverges from the declared total": {
			input: input{gatewayResult: domain.StatementExtractResult{
				DocumentType: domain.DocInvoice,
				Confidence:   0.95,
				InvoiceMeta:  &domain.InvoiceMeta{TotalAmount: &wrongTotal},
				Movements: []domain.ExtractedMovement{
					{Date: "2026-07-03", Description: "COMPRA A", Amount: -10000},
				},
			}},
			expected: expected{
				warnTypes:        []string{domain.WarningTotalAmountMismatch},
				mismatchExpected: "-9999.99",
				mismatchDetected: "-100.00",
			},
		},
		"should leave a bank statement untouched": {
			input: input{gatewayResult: domain.StatementExtractResult{
				DocumentType: domain.DocStatement,
				Confidence:   0.95,
				Movements: []domain.ExtractedMovement{
					{Date: "2026-07-07", Description: "PAGAMENTO ON LINE", Amount: -521259},
				},
			}},
			expected: expected{},
		},
	}

	rawBytes := []byte("file-bytes")

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				visionGw = &MockStatementVisionGateway{}
				classGw  = &MockStatementClassificationGateway{}
				movRepo  = &MockStatementMovementRepository{}
				catRepo  = &MockStatementCategoryRepository{}
				uc       = newStatementUseCase(visionGw, classGw, movRepo, catRepo)
			)
			defer visionGw.AssertExpectations(t)
			visionGw.On("ExtractMovements", rawBytes, "application/pdf", "invoice").
				Return(tc.input.gatewayResult, nil)

			// Act
			result, err := uc.Extract(authedCtx(), rawBytes, "application/pdf", "", "invoice", nil)

			// Assert
			assert.ErrorIs(t, err, nil)
			assert.Equal(t, len(tc.input.gatewayResult.Movements), len(result.Movements),
				"no movement may be removed from the list")
			assert.Equal(t, tc.expected.excludedDescriptions, excludedDescriptionsOf(result))
			for _, want := range tc.expected.warnTypes {
				assert.True(t, result.HasWarning(want), "expected warning %q in %v", want, result.Warnings)
			}
			assert.Equal(t, tc.expected.mismatchExpected, warningField(result, domain.WarningTotalAmountMismatch, true))
			assert.Equal(t, tc.expected.mismatchDetected, warningField(result, domain.WarningTotalAmountMismatch, false))
		})
	}
}

// excludedDescriptionsOf devolve as descrições dos itens marcados como fora da fatura.
func excludedDescriptionsOf(r domain.StatementExtractResult) []string {
	var out []string
	for _, m := range r.Movements {
		if m.Excluded && m.ExclusionReason == domain.ExclusionReasonInvoicePayment {
			out = append(out, m.Description)
		}
	}
	return out
}

// warningField devolve Expected (expected=true) ou Detected do warning informado.
func warningField(r domain.StatementExtractResult, warningType string, expected bool) string {
	for _, w := range r.Warnings {
		if w.Type != warningType {
			continue
		}
		if expected {
			return w.Expected
		}
		return w.Detected
	}
	return ""
}

// --- ConfirmInvoice ---

func TestStatementUseCase_ConfirmInvoice(t *testing.T) {
	creditCardID := uuid.New()
	invoiceID := uuid.New()
	paidInvoiceID := uuid.New()
	catID := uuid.New()
	walletID := uuid.New()
	uncategorizedID := uuid.MustParse(domain.UncategorizedCategoryID)

	// Cartão com carteira default (exigida no caminho de fatura), fechamento no
	card := domain.CreditCard{ID: &creditCardID, ClosingDay: 3, DueDay: 10, CreditLimit: 10000000, DefaultWalletID: &walletID}
	open := cardInvoice(t, invoiceID, creditCardID, "2026-05-01", "2030-01-01", false)
	paid := cardInvoice(t, paidInvoiceID, creditCardID, "2026-04-01", "2026-04-30", true)

	item := func(date, description string, amount money.Cents) domain.ExtractedMovement {
		return domain.ExtractedMovement{Date: date, Description: description, Amount: amount}
	}
	netflix := item("2026-05-12", "NETFLIX", -5590)
	netflix.CategoryID = &catID
	installment := installmentItem("2026-05-12", "MERCADO LIVRE PARCELA 03/12", -12000, 3, 12)
	installmentHashes := func(indexes ...int) map[string]bool {
		existing := map[string]bool{}
		for _, i := range indexes {
			existing[domain.ComputeIdempotencyHash("user-123", creditCardID.String(),
				mustParseDate("2026-05-12").AddDate(0, i, 0), -12000, installment.Description)] = true
		}
		return existing
	}
	excluded := func(date, description string, amount money.Cents, reason string) domain.ExtractedMovement {
		m := item(date, description, amount)
		m.Excluded, m.ExclusionReason = true, reason
		return m
	}

	type expected struct {
		created  int
		skipped  int
		already  int
		delta    money.Cents
		category *uuid.UUID
		err      error
	}

	tests := map[string]struct {
		movements []domain.ExtractedMovement
		store     fakeImportStore
		ctx       context.Context
		expected  expected
	}{
		"should create movement with TypePayment=credit_card and IsPaid=false": {
			movements: []domain.ExtractedMovement{netflix},
			expected:  expected{created: 1, delta: -5590, category: &catID},
		},
		"should use uncategorized category when category_id is nil": {
			movements: []domain.ExtractedMovement{item("2026-05-12", "SPOTIFY", -2990)},
			expected:  expected{created: 1, delta: -2990, category: &uncategorizedID},
		},
		"should skip only the item with an unreadable date": {
			movements: []domain.ExtractedMovement{item("2026-13-45", "UBER", -1890), item("2026-05-12", "SPOTIFY", -2990)},
			expected:  expected{created: 1, skipped: 1, delta: -2990},
		},
		"should reject the whole import before saving anything when an invoice is paid": {
			movements: []domain.ExtractedMovement{item("2026-05-12", "SPOTIFY", -2990), item("2026-04-12", "NETFLIX", -5590)},
			expected:  expected{err: ErrInvoiceAlreadyPaid},
		},
		"should skip duplicate movement scoped by credit_card_id": {
			movements: []domain.ExtractedMovement{item("2026-05-12", "DUPLICATE", -5000)},
			store: fakeImportStore{existing: map[string]bool{domain.ComputeIdempotencyHash(
				"user-123", creditCardID.String(), mustParseDate("2026-05-12"), -5000, "DUPLICATE"): true}},
			expected: expected{skipped: 1, already: 1},
		},
		"should return ErrInvoiceAlreadyPaid when target invoice is paid": {
			movements: []domain.ExtractedMovement{item("2026-04-12", "PAID INVOICE ITEM", -10000)},
			expected:  expected{err: ErrInvoiceAlreadyPaid},
		},
		"should return error when credit_card not found": {
			movements: []domain.ExtractedMovement{item("2026-05-12", "ITEM", -1000)},
			store:     fakeImportStore{cardErr: assert.AnError},
			expected:  expected{err: assert.AnError},
		},
		"should skip the previous invoice payment line even when the client sends it unmarked": {
			movements: []domain.ExtractedMovement{item("2026-07-07", "PAGAMENTO ON LINE", -521259)},
			expected:  expected{skipped: 1},
		},
		"should skip a movement flagged as excluded by the extract": {
			movements: []domain.ExtractedMovement{excluded("2026-07-07", "QUALQUER COISA", -10000, domain.ExclusionReasonInvoicePayment)},
			expected:  expected{skipped: 1},
		},
		"should skip an advance_payment line flagged by the extract": {
			movements: []domain.ExtractedMovement{excluded("2026-07-07", "Pagamento da fatura de julho/2026", 15000, domain.ExclusionReasonAdvancePayment)},
			expected:  expected{skipped: 1},
		},
		"should skip an advance payment line the client sends unmarked (payment is never an expense)": {
			movements: []domain.ExtractedMovement{item("2026-07-07", "Pagamento da fatura de julho/2026", 15000)},
			expected:  expected{skipped: 1},
		},
		"should return error when movements is empty": {
			movements: []domain.ExtractedMovement{},
			expected:  expected{err: domain.ErrInvalidInput},
		},
		"should return error for unauthenticated context": {
			movements: []domain.ExtractedMovement{item("2026-05-12", "ITEM", -1000)},
			ctx:       context.Background(),
			expected:  expected{err: domain.ErrUnauthorized},
		},
		"should generate installment series for movement with installment data": {
			movements: []domain.ExtractedMovement{installment},
			expected:  expected{created: 10, delta: -120000},
		},
		"should skip all installments on re-import (dedup must cover full series, not just installment #1)": {
			movements: []domain.ExtractedMovement{installment},
			store:     fakeImportStore{existing: installmentHashes(0, 1, 2, 3, 4, 5, 6, 7, 8, 9)},
			expected:  expected{skipped: 10, already: 10},
		},
		"should skip only the already-imported installments, creating the remaining ones": {
			movements: []domain.ExtractedMovement{installment},
			store:     fakeImportStore{existing: installmentHashes(1, 2)},
			expected:  expected{created: 8, skipped: 2, already: 2, delta: -96000},
		},
		"should fail the whole import without touching totals when a movement fails to persist": {
			movements: []domain.ExtractedMovement{netflix},
			store:     fakeImportStore{insertErr: assert.AnError},
			expected:  expected{err: assert.AnError},
		},
		"should fail the whole import when an installment series fails to persist": {
			movements: []domain.ExtractedMovement{installment},
			store:     fakeImportStore{insertErr: assert.AnError},
			expected:  expected{err: assert.AnError},
		},
		"should report a paid future invoice and import the other installments": {
			movements: []domain.ExtractedMovement{installmentItem("2026-03-12", "LOJA PARCELA 1/3", -1000, 1, 3)},
			store: fakeImportStore{invoices: []domain.Invoice{
				cardInvoice(t, invoiceID, creditCardID, "2026-03-01", "2026-03-31", false),
				paid,
				cardInvoice(t, uuid.New(), creditCardID, "2026-05-01", "2026-05-31", false),
			}},
			expected: expected{created: 2, skipped: 1},
		},
		"should return ErrImportInProgress when the account lock is not available": {
			movements: []domain.ExtractedMovement{netflix},
			store:     fakeImportStore{lockErr: repository.ErrLockNotAvailable},
			expected:  expected{err: ErrImportInProgress},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			store := tc.store
			store.card = card
			if store.invoices == nil {
				store.invoices = []domain.Invoice{paid, open}
			}
			ctx := tc.ctx
			if ctx == nil {
				ctx = authedCtx()
			}
			uc := newConfirmUseCase(&store, nil, nil)

			// Act
			result, err := uc.ConfirmInvoice(ctx, domain.InvoiceConfirmInput{CreditCardID: creditCardID, Movements: tc.movements})

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.created, result.Created)
			assert.Equal(t, tc.expected.skipped, result.Skipped)
			assert.Equal(t, tc.expected.already, result.AlreadyImported)
			if tc.expected.err != nil || tc.expected.created == 0 {
				assert.True(t, store.wroteNothing())
				return
			}
			require.Len(t, store.movements, tc.expected.created)
			for _, m := range store.movements {
				assert.Equal(t, domain.TypePaymentCreditCard, m.TypePayment)
				assert.False(t, m.IsPaid)
				assert.Equal(t, &walletID, m.WalletID)
			}
			if tc.expected.category != nil {
				assert.Equal(t, tc.expected.category, store.movements[0].CategoryID)
			}
			if tc.expected.delta != 0 {
				assert.Equal(t, tc.expected.delta, store.invoiceDeltas[invoiceID])
				assert.Equal(t, tc.expected.delta, store.limitDelta)
			}
		})
	}
}

// --- Extract: enriquecimentos de fatura (Fase 6) ---

func TestStatementUseCase_Extract_InvoiceEnrichment(t *testing.T) {
	var (
		creditCardID = uuid.New()
		walletID     = uuid.New()
		groupID      = uuid.New()
		registeredID = uuid.New()
	)

	creditCard := domain.CreditCard{
		ID:              &creditCardID,
		ClosingDay:      3,
		DueDay:          10,
		CreditLimit:     10000000,
		DefaultWalletID: &walletID,
	}

	registeredInstallment := domain.Movement{
		ID:          &registeredID,
		Description: "TV da sala",
		Amount:      -11990,
		CreditCardInfo: &domain.CreditCardMovement{
			CreditCardID:       &creditCardID,
			InstallmentGroupID: &groupID,
			InstallmentNumber:  intPtr(3),
			TotalInstallments:  intPtr(12),
		},
	}

	sameRootInstallment := registeredInstallment
	sameRootInstallment.Description = "Mercado Livre 02/12"

	type (
		input struct {
			gatewayResult domain.StatementExtractResult
			creditCardID  *uuid.UUID
		}
		expected struct {
			exclusionReasons []string
			linkedGroups     []string
			matchedGroups    []string
			warnTypes        []string
		}
	)

	tests := map[string]struct {
		// input
		input input
		// mocks
		mockSetup func(*MockStatementMovementRepository, *MockStatementCreditCardRepository)
		// expected
		expected expected
	}{
		"should mark as future installment the item dated after the invoice period end": {
			input: input{
				creditCardID: &creditCardID,
				gatewayResult: invoiceExtraction(
					domain.ExtractedMovement{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -10000},
					domain.ExtractedMovement{Date: "2026-05-20", Description: "IFOOD", Amount: -6000},
					installmentItem("2026-09-03", "DROGARIA SP PARCELA 03 DE 03", -19867, 3, 3),
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
			},
			expected: expected{
				exclusionReasons: []string{"", "", domain.ExclusionReasonFutureInstallment},
				linkedGroups:     []string{"", "", ""},
				matchedGroups:    []string{"", "", ""},
				warnTypes:        []string{domain.WarningFutureInstallmentExcluded},
			},
		},
		"should not mark a non-installment item dated after the invoice period end": {
			input: input{
				creditCardID: &creditCardID,
				gatewayResult: invoiceExtraction(
					domain.ExtractedMovement{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -10000},
					domain.ExtractedMovement{Date: "2026-09-03", Description: "POSTO SHELL", Amount: -22000},
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
			},
			expected: expected{
				// Compra comum depois do fechamento pertence à fatura seguinte e é
				// parenteada pela resolução por data (AYD-004 decisão 2). Marcá-la faria
				// o usuário perdê-la — a decisão 7 vale só para PARCELAS.
				exclusionReasons: []string{"", ""},
				linkedGroups:     []string{"", ""},
				matchedGroups:    []string{"", ""},
				warnTypes:        nil,
			},
		},
		"should not mark an item dated inside the invoice period": {
			input: input{
				creditCardID: &creditCardID,
				gatewayResult: invoiceExtraction(
					domain.ExtractedMovement{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -10000},
					domain.ExtractedMovement{Date: "2026-06-03", Description: "IFOOD", Amount: -6000},
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
			},
			expected: expected{
				exclusionReasons: []string{"", ""},
				linkedGroups:     []string{"", ""},
				matchedGroups:    []string{"", ""},
				warnTypes:        nil,
			},
		},
		"should pre-link the item when the installment match has high confidence": {
			input: input{
				creditCardID: &creditCardID,
				gatewayResult: invoiceExtraction(
					installmentItem("2026-05-12", "MERCADO LIVRE PARCELA 03/12", -11990, 3, 12),
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
				movRepo.On("FindInstallmentCandidatesByCreditCard", creditCardID, 12).
					Return(domain.MovementList{sameRootInstallment}, nil)
			},
			expected: expected{
				exclusionReasons: []string{""},
				linkedGroups:     []string{groupID.String()},
				matchedGroups:    []string{groupID.String()},
				warnTypes:        []string{domain.WarningInstallmentMatchFound},
			},
		},
		"should only suggest the match when the description root diverges": {
			input: input{
				creditCardID: &creditCardID,
				gatewayResult: invoiceExtraction(
					installmentItem("2026-05-12", "MAGALU*MAGAZINELUIZA PARC 03/12", -11990, 3, 12),
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
				ccRepo.On("FindByID", creditCardID).Return(creditCard, nil)
				movRepo.On("FindInstallmentCandidatesByCreditCard", creditCardID, 12).
					Return(domain.MovementList{registeredInstallment}, nil)
			},
			expected: expected{
				exclusionReasons: []string{""},
				linkedGroups:     []string{""},
				matchedGroups:    []string{groupID.String()},
				warnTypes:        []string{domain.WarningInstallmentMatchFound},
			},
		},
		"should not enrich anything when credit_card_id is absent": {
			input: input{
				creditCardID: nil,
				gatewayResult: invoiceExtraction(
					domain.ExtractedMovement{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -10000},
					installmentItem("2026-09-03", "DROGARIA SP PARCELA 03 DE 03", -19867, 3, 3),
				),
			},
			mockSetup: func(movRepo *MockStatementMovementRepository, ccRepo *MockStatementCreditCardRepository) {
			},
			expected: expected{
				exclusionReasons: []string{"", ""},
				linkedGroups:     []string{"", ""},
				matchedGroups:    []string{"", ""},
				warnTypes:        nil,
			},
		},
	}

	rawBytes := []byte("file-bytes")

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				visionGw    = &MockStatementVisionGateway{}
				classGw     = &MockStatementClassificationGateway{}
				movRepo     = &MockStatementMovementRepository{}
				catRepo     = &MockStatementCategoryRepository{}
				invoiceUC   = &MockStatementInvoiceUseCase{}
				invoiceRepo = &MockInvoiceRepository{}
				ccRepo      = &MockStatementCreditCardRepository{}
				uc          = newStatementUseCaseWithInvoice(visionGw, classGw, movRepo, catRepo, invoiceUC, invoiceRepo, ccRepo)
			)
			defer visionGw.AssertExpectations(t)
			defer movRepo.AssertExpectations(t)
			defer ccRepo.AssertExpectations(t)
			visionGw.On("ExtractMovements", rawBytes, "application/pdf", "invoice").
				Return(tc.input.gatewayResult, nil)
			tc.mockSetup(movRepo, ccRepo)

			// Act
			result, err := uc.Extract(authedCtx(), rawBytes, "application/pdf", "", "invoice", tc.input.creditCardID)

			// Assert
			assert.ErrorIs(t, err, nil)
			assert.Equal(t, len(tc.input.gatewayResult.Movements), len(result.Movements),
				"no movement may be removed from the list")
			assert.Equal(t, tc.expected.exclusionReasons, exclusionReasonsOf(result))
			assert.Equal(t, tc.expected.linkedGroups, linkedGroupsOf(result))
			assert.Equal(t, tc.expected.matchedGroups, matchedGroupsOf(result))
			assert.Equal(t, tc.expected.warnTypes, enrichmentWarningsOf(result))
		})
	}
}

// --- ConfirmInvoice: vínculo de parcela já registrada (Fase 6) ---

func TestStatementUseCase_ConfirmInvoice_InstallmentLink(t *testing.T) {
	var (
		creditCardID  = uuid.New()
		otherCardID   = uuid.New()
		walletID      = uuid.New()
		invoiceID     = uuid.New()
		groupID       = uuid.New()
		registeredID  = uuid.New()
		registeredAt  = mustParseDate("2026-05-12")
		targetInvoice = domain.Invoice{
			ID: &invoiceID, CreditCardID: &creditCardID, Amount: -50000,
			PeriodStart: mustParseDate("2026-05-01"), PeriodEnd: mustParseDate("2030-01-01"),
		}
	)

	creditCard := domain.CreditCard{
		ID:              &creditCardID,
		ClosingDay:      3,
		DueDay:          10,
		CreditLimit:     10000000,
		DefaultWalletID: &walletID,
	}

	registered := domain.Movement{
		ID:          &registeredID,
		Description: "TV da sala",
		Amount:      -12000,
		Date:        &registeredAt,
		IsPaid:      false,
		CreditCardInfo: &domain.CreditCardMovement{
			InvoiceID:          &invoiceID,
			CreditCardID:       &creditCardID,
			InstallmentGroupID: &groupID,
			InstallmentNumber:  intPtr(3),
			TotalInstallments:  intPtr(12),
		},
	}

	registeredOnAnotherCard := registered
	registeredOnAnotherCard.CreditCardInfo = &domain.CreditCardMovement{
		InvoiceID:          &invoiceID,
		CreditCardID:       &otherCardID,
		InstallmentGroupID: &groupID,
		InstallmentNumber:  intPtr(3),
		TotalInstallments:  intPtr(12),
	}

	linkedItem := installmentItem("2026-05-12", "MERCADO LIVRE PARCELA 03/12", -12050, 3, 12)
	linkedItem.InstallmentGroupID = &groupID

	tightCard := creditCard
	tightCard.CreditLimit = 10000
	walletlessCard := creditCard
	walletlessCard.DefaultWalletID = nil

	type expected struct {
		created int
		skipped int
		err     error
		amounts map[uuid.UUID]money.Cents
		delta   money.Cents
	}

	tests := map[string]struct {
		movements []domain.ExtractedMovement
		card      domain.CreditCard
		series    domain.MovementList
		expected  expected
	}{
		"should update only the installment amount and skip the whole series": {
			movements: []domain.ExtractedMovement{linkedItem},
			series:    domain.MovementList{registered},
			expected:  expected{skipped: 10, amounts: map[uuid.UUID]money.Cents{registeredID: -12050}, delta: -50},
		},
		"should create the series when the linked group belongs to another card": {
			movements: []domain.ExtractedMovement{linkedSeriesItem(groupID)},
			series:    domain.MovementList{registeredOnAnotherCard},
			expected:  expected{created: 10, delta: -120000},
		},
		"should create the series when the linked group does not exist or belongs to another user": {
			movements: []domain.ExtractedMovement{linkedSeriesItem(groupID)},
			expected:  expected{created: 10, delta: -120000},
		},
		"should skip the item dated after the invoice period end": {
			movements: []domain.ExtractedMovement{
				{Date: "2026-05-12", Description: "MERCADO LIVRE", Amount: -10000},
				{Date: "2026-05-20", Description: "IFOOD", Amount: -6000},
				installmentItem("2026-09-03", "DROGARIA SP PARCELA 03 DE 03", -19867, 3, 3),
			},
			expected: expected{created: 2, skipped: 1, delta: -16000},
		},
		"should import an item above the card limit": {
			movements: []domain.ExtractedMovement{{Date: "2026-05-12", Description: "NOTEBOOK", Amount: -500000}},
			card:      tightCard,
			expected:  expected{created: 1, delta: -500000},
		},
		"should return ErrCreditCardNoDefaultWallet when the card has no default wallet": {
			movements: []domain.ExtractedMovement{{Date: "2026-05-12", Description: "NETFLIX", Amount: -5590}},
			card:      walletlessCard,
			expected:  expected{err: ErrCreditCardNoDefaultWallet},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			if tc.card.ID == nil {
				tc.card = creditCard
			}
			store := &fakeImportStore{card: tc.card, installments: tc.series, invoices: []domain.Invoice{targetInvoice}}
			uc := newConfirmUseCase(store, nil, nil)

			// Act
			result, err := uc.ConfirmInvoice(authedCtx(), domain.InvoiceConfirmInput{CreditCardID: creditCardID, Movements: tc.movements})

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.created, result.Created)
			assert.Equal(t, tc.expected.skipped, result.Skipped)
			assert.Len(t, store.movements, tc.expected.created)
			assert.Equal(t, tc.expected.amounts, store.amounts)
			assert.Equal(t, tc.expected.delta, store.limitDelta)
			assert.Equal(t, tc.expected.delta, store.invoiceDeltas[invoiceID])
			assert.Empty(t, store.links)
		})
	}
}

// --- fixtures & projections ---

func intPtr(v int) *int {
	return &v
}

func invoiceExtraction(movements ...domain.ExtractedMovement) domain.StatementExtractResult {
	return domain.StatementExtractResult{
		DocumentType: domain.DocInvoice,
		Confidence:   0.94,
		Movements:    movements,
	}
}

func installmentItem(date, description string, amount money.Cents, number, total int) domain.ExtractedMovement {
	return domain.ExtractedMovement{
		Date:              date,
		Description:       description,
		Amount:            amount,
		InstallmentNumber: intPtr(number),
		TotalInstallments: intPtr(total),
	}
}

// linkedSeriesItem devolve um item parcelado que o cliente mandou vinculado a um
// grupo — usado nos cenários em que o vínculo é rejeitado e o item cai no
// caminho normal de criação da série.
func linkedSeriesItem(groupID uuid.UUID) domain.ExtractedMovement {
	item := installmentItem("2026-05-12", "MERCADO LIVRE PARCELA 03/12", -12000, 3, 12)
	item.InstallmentGroupID = &groupID
	return item
}

func exclusionReasonsOf(r domain.StatementExtractResult) []string {
	out := make([]string, len(r.Movements))
	for i, m := range r.Movements {
		out[i] = m.ExclusionReason
	}
	return out
}

func linkedGroupsOf(r domain.StatementExtractResult) []string {
	out := make([]string, len(r.Movements))
	for i, m := range r.Movements {
		out[i] = uuidOrEmpty(m.InstallmentGroupID)
	}
	return out
}

func matchedGroupsOf(r domain.StatementExtractResult) []string {
	out := make([]string, len(r.Movements))
	for i, m := range r.Movements {
		if m.InstallmentMatch != nil {
			out[i] = m.InstallmentMatch.InstallmentGroupID.String()
		}
	}
	return out
}

// enrichmentWarningsOf devolve só os warnings da Fase 6, na ordem em que são emitidos.
func enrichmentWarningsOf(r domain.StatementExtractResult) []string {
	var out []string
	for _, w := range r.Warnings {
		switch w.Type {
		case domain.WarningFutureInstallmentExcluded, domain.WarningInstallmentMatchFound:
			out = append(out, w.Type)
		}
	}
	return out
}

func uuidOrEmpty(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func TestStatementUseCase_Confirm_WalletBalance(t *testing.T) {
	walletID := uuid.New()
	otherWalletID := uuid.New()
	recurrenceID := uuid.New()
	occurrenceID := uuid.New()
	occurredAt := mustParseDate("2026-08-05")
	bakery := domain.ExtractedMovement{Description: "PADARIA", Amount: -2380, Date: "2026-08-12"}

	tests := map[string]struct {
		movement    domain.ExtractedMovement
		store       fakeImportStore
		wantCreated int
		wantDeltas  map[uuid.UUID]money.Cents
		wantErr     error
	}{
		"a new line moves the wallet balance by its amount": {
			movement:    bakery,
			wantCreated: 1,
			wantDeltas:  map[uuid.UUID]money.Cents{walletID: -2380},
		},
		"a line linked to an occurrence already paid elsewhere undoes the old effect": {
			movement: domain.ExtractedMovement{Description: "CONTA DE LUZ", Amount: -18742, Date: "2026-08-08", RecurrenceID: &recurrenceID},
			store: fakeImportStore{occurrences: domain.MovementList{{
				ID: &occurrenceID, RecurrentID: &recurrenceID, Date: &occurredAt,
				Amount: -18000, IsPaid: true, WalletID: &otherWalletID,
			}}},
			wantCreated: 1,
			wantDeltas:  map[uuid.UUID]money.Cents{walletID: -18742, otherWalletID: 18000},
		},
		"a line that fails to be saved fails the import without touching the balance": {
			movement: bakery,
			store:    fakeImportStore{insertErr: assert.AnError},
			wantErr:  assert.AnError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			store := tc.store
			uc := newConfirmUseCase(&store, nil, nil)

			// Act
			result, err := uc.Confirm(authedCtx(), domain.StatementConfirmInput{
				WalletID:  walletID,
				Movements: []domain.ExtractedMovement{tc.movement},
			})

			// Assert
			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantCreated, result.Created)
			assert.Equal(t, 0, result.Skipped)
			assert.Equal(t, tc.wantDeltas, store.walletDeltas)
		})
	}
}
