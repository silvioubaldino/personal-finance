package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/infrastructure/repository/transaction"
	"personal-finance/pkg/clock"
	"personal-finance/pkg/metrics"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type InvoiceRepository interface {
	Add(ctx context.Context, tx *gorm.DB, invoice domain.Invoice) (domain.Invoice, error)
	FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error)
	FindOpenByMonth(ctx context.Context, date time.Time) ([]domain.Invoice, error)
	FindByMonth(ctx context.Context, date time.Time) ([]domain.Invoice, error)
	FindByPeriod(ctx context.Context, period domain.Period) ([]domain.Invoice, error)
	FindByMonthAndCreditCard(ctx context.Context, date time.Time, creditCardID uuid.UUID) (domain.Invoice, error)
	FindOpenByCreditCard(ctx context.Context, creditCardID uuid.UUID) ([]domain.Invoice, error)
	FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Invoice, error)
	AddAmount(ctx context.Context, tx *gorm.DB, id uuid.UUID, delta float64) (domain.Invoice, error)
	UpdateStatus(ctx context.Context, tx *gorm.DB, id uuid.UUID, isPaid bool, paymentDate *time.Time, walletID *uuid.UUID) (domain.Invoice, error)
	FindUnpaid(ctx context.Context) ([]domain.Invoice, error)
}

type movRepo interface {
	Add(ctx context.Context, tx *gorm.DB, movement domain.Movement) (domain.Movement, error)
	FindByID(ctx context.Context, id uuid.UUID) (domain.Movement, error)
	FindByIDForUpdate(ctx context.Context, tx *gorm.DB, id uuid.UUID) (domain.Movement, error)
	FindByInvoiceID(ctx context.Context, invoiceID uuid.UUID) (domain.MovementList, error)
	FindByInvoiceIDs(ctx context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error)
	FindInvoicePaymentByInvoiceID(ctx context.Context, invoiceID uuid.UUID) (domain.Movement, error)
	FindAdvancePaymentsByInvoiceIDs(ctx context.Context, invoiceIDs []uuid.UUID) (domain.MovementList, error)
	Delete(ctx context.Context, tx *gorm.DB, id uuid.UUID) error
	DeleteByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error
	PayByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error
	RevertPayByInvoiceID(ctx context.Context, tx *gorm.DB, invoiceID uuid.UUID) error
}

type Invoice struct {
	repo           InvoiceRepository
	creditCardRepo CreditCardRepository
	walletRepo     WalletRepository
	movementRepo   movRepo
	txManager      transaction.Manager
}

func NewInvoice(
	repo InvoiceRepository,
	creditCardRepo CreditCardRepository,
	walletRepo WalletRepository,
	movementRepo movRepo,
	txManager transaction.Manager,
) Invoice {
	return Invoice{
		repo:           repo,
		creditCardRepo: creditCardRepo,
		walletRepo:     walletRepo,
		movementRepo:   movementRepo,
		txManager:      txManager,
	}
}

func (uc Invoice) FindOrCreateInvoiceForMovement(ctx context.Context, invoiceID *uuid.UUID, creditCardID *uuid.UUID, movementDate time.Time) (domain.Invoice, error) {
	if invoiceID != nil {
		invoice, err := uc.repo.FindByID(ctx, *invoiceID)
		if err != nil {
			if !errors.Is(err, repository.ErrInvoiceNotFound) {
				return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
			}
		}
		if invoice.ID != nil {
			return invoice, nil
		}
	}

	invoices, err := uc.repo.FindByMonthAndCreditCard(ctx, movementDate, *creditCardID)
	if err != nil {
		if !errors.Is(err, repository.ErrInvoiceNotFound) {
			return domain.Invoice{}, err
		}
	}

	if invoices.ID != nil {
		return invoices, nil
	}

	return uc.create(ctx, *creditCardID, movementDate)
}

func (uc Invoice) create(ctx context.Context, creditCardID uuid.UUID, movementDate time.Time) (domain.Invoice, error) {
	creditCard, err := uc.creditCardRepo.FindByID(ctx, creditCardID)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding credit card: %w", err)
	}

	invoice := domain.BuildInvoice(creditCard, movementDate)

	var result domain.Invoice
	err = uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		createdInvoice, err := uc.repo.Add(ctx, tx, invoice)
		if err != nil {
			return fmt.Errorf("error creating new invoice: %w", err)
		}
		result = createdInvoice
		return nil
	})
	if err != nil {
		return domain.Invoice{}, err
	}

	metrics.IncBusiness(ctx, "biz_invoices_generated_total", 1)

	return result, nil
}

// FindDetailedInvoicesByPeriod devolve as Invoices que vencem no período (due_date, mesma
// convenção de FindByMonth) com seus itens. O período é honrado por inteiro: para um período
// de um mês o resultado é o mesmo de antes, e um período multi-mês (o span de
// /v2/dashboard/summary) devolve todas as faturas do span numa só passada.
func (uc Invoice) FindDetailedInvoicesByPeriod(ctx context.Context, period domain.Period) ([]domain.DetailedInvoice, error) {
	invoices, err := uc.repo.FindByPeriod(ctx, period)
	if err != nil {
		return []domain.DetailedInvoice{}, err
	}

	invoiceIDs := make([]uuid.UUID, 0, len(invoices))
	for _, invoice := range invoices {
		if invoice.ID != nil {
			invoiceIDs = append(invoiceIDs, *invoice.ID)
		}
	}

	movements, err := uc.movementRepo.FindByInvoiceIDs(ctx, invoiceIDs)
	if err != nil {
		return []domain.DetailedInvoice{}, err
	}

	movementsByInvoice := make(map[uuid.UUID]domain.MovementList, len(invoiceIDs))
	for _, movement := range movements {
		if movement.CreditCardInfo == nil || movement.CreditCardInfo.InvoiceID == nil {
			continue
		}
		invoiceID := *movement.CreditCardInfo.InvoiceID
		movementsByInvoice[invoiceID] = append(movementsByInvoice[invoiceID], movement)
	}

	invoices, err = uc.withAdvancePayments(ctx, invoices)
	if err != nil {
		return []domain.DetailedInvoice{}, err
	}

	detailedInvoices := make([]domain.DetailedInvoice, len(invoices))
	for i, invoice := range invoices {
		var invoiceMovements domain.MovementList
		if invoice.ID != nil {
			invoiceMovements = movementsByInvoice[*invoice.ID]
		}
		detailedInvoices[i] = domain.DetailedInvoice{
			Invoice:   invoice,
			Movements: invoiceMovements,
		}
	}

	return detailedInvoices, nil
}

func (uc Invoice) FindByMonth(ctx context.Context, date time.Time) ([]domain.Invoice, error) {
	result, err := uc.repo.FindOpenByMonth(ctx, date)
	if err != nil {
		return []domain.Invoice{}, fmt.Errorf("error finding invoices by period: %w", err)
	}
	return uc.withAdvancePayments(ctx, result)
}

func (uc Invoice) FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	result, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
	}
	return uc.withAdvancePayment(ctx, result)
}

func (uc Invoice) FindUnpaid(ctx context.Context) ([]domain.Invoice, error) {
	invoices, err := uc.repo.FindUnpaid(ctx)
	if err != nil {
		return nil, fmt.Errorf("error finding unpaid invoices: %w", err)
	}
	return uc.withAdvancePayments(ctx, invoices)
}

func (uc Invoice) UpdateAmount(ctx context.Context, id uuid.UUID, amount float64) (domain.Invoice, error) {
	invoice, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
	}

	if invoice.IsPaid {
		return domain.Invoice{}, ErrInvoiceCannotModify
	}

	var result domain.Invoice
	err = uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		locked, err := uc.repo.FindByIDForUpdate(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("error finding invoice: %w", err)
		}
		if locked.IsPaid {
			return ErrInvoiceCannotModify
		}

		updatedInvoice, err := uc.repo.AddAmount(ctx, tx, id, amount)
		if err != nil {
			return fmt.Errorf("error updating invoice amount: %w", err)
		}
		result = updatedInvoice
		return nil
	})
	if err != nil {
		return domain.Invoice{}, err
	}

	return result, nil
}

type PayInvoiceInput struct {
	WalletID             uuid.UUID
	PaymentDate          *time.Time
	Amount               *float64
	IdempotencyHash      *string
	AllowNegativeBalance bool
}

func (uc Invoice) Pay(ctx context.Context, id uuid.UUID, walletID uuid.UUID, paymentDate *time.Time, amount *float64) (domain.Invoice, error) {
	return uc.PayInvoice(ctx, id, PayInvoiceInput{WalletID: walletID, PaymentDate: paymentDate, Amount: amount})
}

func (uc Invoice) PayInvoice(ctx context.Context, id uuid.UUID, input PayInvoiceInput) (domain.Invoice, error) {
	walletID, paymentDate, amount := input.WalletID, input.PaymentDate, input.Amount

	current, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
	}

	if current.IsPaid {
		return domain.Invoice{}, domain.WrapConflict(ErrInvoiceAlreadyPaid, "pay invoice")
	}

	if paymentDate == nil {
		now := clock.Now(ctx)
		paymentDate = &now
	}

	var result domain.Invoice
	err = uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		invoice, err := uc.lockInvoiceAndNext(ctx, tx, current, amount != nil)
		if err != nil {
			return err
		}

		if invoice.IsPaid {
			return domain.WrapConflict(ErrInvoiceAlreadyPaid, "pay invoice")
		}

		wallet, err := uc.walletRepo.FindByID(ctx, &walletID)
		if err != nil {
			return fmt.Errorf("error finding wallet: %w", err)
		}

		advancePaid, err := uc.advancePaidAmount(ctx, *invoice.ID)
		if err != nil {
			return err
		}
		remaining := domain.RoundCents(invoice.Amount - advancePaid)

		paidAmount := remaining
		if amount != nil {
			if *amount > 0 {
				normalized := -*amount
				paidAmount = normalized
			} else {
				paidAmount = *amount
			}

			if paidAmount < remaining || paidAmount >= 0 {
				return domain.WrapInvalidInput(ErrInvalidPaymentAmount, "pay invoice")
			}
		}

		if !input.AllowNegativeBalance && !wallet.HasSufficientBalance(paidAmount) {
			return fmt.Errorf("error paying invoice: %w", domain.ErrWalletInsufficient)
		}

		updatedInvoice, err := uc.repo.UpdateStatus(ctx, tx, id, true, paymentDate, &walletID)
		if err != nil {
			return fmt.Errorf("error marking invoice as paid: %w", err)
		}
		result = updatedInvoice

		paymentMovement := buildMovementWithAmount(result, paidAmount)
		paymentMovement.IdempotencyHash = input.IdempotencyHash
		_, err = uc.movementRepo.Add(ctx, tx, paymentMovement)
		if err != nil {
			return fmt.Errorf("error creating movement: %w", err)
		}

		if err := uc.movementRepo.PayByInvoiceID(ctx, tx, id); err != nil {
			return fmt.Errorf("error marking movements as paid: %w", err)
		}

		if err := uc.handleRemainder(ctx, tx, invoice, remaining, paidAmount); err != nil {
			return err
		}

		_, err = uc.creditCardRepo.UpdateLimitDelta(ctx, tx, *invoice.CreditCardID, -paidAmount)
		if err != nil {
			return fmt.Errorf("error updating credit card limit: %w", err)
		}

		if err := uc.walletRepo.AddBalance(ctx, tx, &walletID, paidAmount); err != nil {
			return fmt.Errorf("error updating wallet balance: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.Invoice{}, err
	}

	metrics.IncBusiness(ctx, "biz_invoices_paid_total", 1)

	return uc.withAdvancePayment(ctx, result)
}

func (uc Invoice) lockInvoiceAndNext(ctx context.Context, tx *gorm.DB, invoice domain.Invoice, withNext bool) (domain.Invoice, error) {
	ids := []uuid.UUID{*invoice.ID}
	if withNext {
		next, err := uc.repo.FindByMonthAndCreditCard(ctx, invoice.DueDate.AddDate(0, 0, 1), *invoice.CreditCardID)
		if err != nil && !errors.Is(err, repository.ErrInvoiceNotFound) {
			return domain.Invoice{}, fmt.Errorf("error finding next invoice: %w", err)
		}
		if next.ID != nil {
			ids = append(ids, *next.ID)
		}
	}

	ledger := newCardLedger()
	if err := ledger.lock(ctx, tx, uc.repo, ids...); err != nil {
		return domain.Invoice{}, err
	}

	return ledger.locked[*invoice.ID], nil
}

func (uc Invoice) handleRemainder(ctx context.Context, tx *gorm.DB, invoice domain.Invoice, remaining, paidAmount float64) error {
	remainder := domain.RoundCents(remaining - paidAmount)
	if remainder == 0 {
		return nil
	}

	nextDate := invoice.DueDate.AddDate(0, 0, 1)
	nextInvoice, err := uc.FindOrCreateInvoiceForMovement(ctx, nil, invoice.CreditCardID, nextDate)
	if err != nil {
		return fmt.Errorf("error finding/creating next invoice: %w", err)
	}

	_, err = uc.repo.AddAmount(ctx, tx, *nextInvoice.ID, remainder)
	if err != nil {
		return fmt.Errorf("error updating next invoice amount: %w", err)
	}

	remainderMovement := buildRemainderMovement(invoice, nextInvoice, remainder, nextDate)
	_, err = uc.movementRepo.Add(ctx, tx, remainderMovement)
	if err != nil {
		return fmt.Errorf("error creating remainder movement: %w", err)
	}

	return nil
}

func (uc Invoice) RevertPayment(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	current, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
	}

	if !current.IsPaid {
		return domain.Invoice{}, domain.WrapConflict(ErrInvoiceNotPaid, "revert invoice payment")
	}

	var result domain.Invoice
	err = uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		invoice, err := uc.lockInvoiceAndNext(ctx, tx, current, true)
		if err != nil {
			return err
		}

		if !invoice.IsPaid {
			return domain.WrapConflict(ErrInvoiceNotPaid, "revert invoice payment")
		}

		paymentMovement, err := uc.movementRepo.FindInvoicePaymentByInvoiceID(ctx, *invoice.ID)
		if err != nil {
			return fmt.Errorf("error finding payment movement: %w", err)
		}
		paidAmount := paymentMovement.Amount

		advancePaid, err := uc.advancePaidAmount(ctx, *invoice.ID)
		if err != nil {
			return err
		}
		remaining := domain.RoundCents(invoice.Amount - advancePaid)

		wallet, err := uc.walletRepo.FindByID(ctx, invoice.WalletID)
		if err != nil {
			return fmt.Errorf("error finding wallet: %w", err)
		}

		if err := wallet.RevertPayment(paidAmount); err != nil {
			return fmt.Errorf("error reverting payment: %w", err)
		}

		updatedInvoice, err := uc.repo.UpdateStatus(ctx, tx, id, false, nil, nil)
		if err != nil {
			return fmt.Errorf("error reverting invoice payment status: %w", err)
		}
		result = updatedInvoice

		err = uc.movementRepo.DeleteByInvoiceID(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("error deleting invoice movement: %w", err)
		}

		if err := uc.movementRepo.RevertPayByInvoiceID(ctx, tx, id); err != nil {
			return fmt.Errorf("error reverting movements pay status: %w", err)
		}

		remainder := domain.RoundCents(remaining - paidAmount)
		if remainder != 0 {
			nextDate := invoice.DueDate.AddDate(0, 0, 1)
			nextInvoice, err := uc.FindOrCreateInvoiceForMovement(ctx, nil, invoice.CreditCardID, nextDate)
			if err != nil {
				return fmt.Errorf("error finding next invoice: %w", err)
			}

			movements, err := uc.movementRepo.FindByInvoiceID(ctx, *nextInvoice.ID)
			if err != nil {
				return fmt.Errorf("error finding movements in next invoice: %w", err)
			}

			for _, mov := range movements {
				if mov.TypePayment == domain.TypePaymentInvoiceRemainder &&
					mov.Date != nil && mov.Date.Equal(nextDate) &&
					mov.Amount == remainder {
					_, err = uc.repo.AddAmount(ctx, tx, *nextInvoice.ID, -remainder)
					if err != nil {
						return fmt.Errorf("error updating next invoice amount: %w", err)
					}

					err = uc.movementRepo.Delete(ctx, tx, *mov.ID)
					if err != nil {
						return fmt.Errorf("error deleting remainder movement: %w", err)
					}
					break
				}
			}
		}

		_, err = uc.creditCardRepo.UpdateLimitDelta(ctx, tx, *invoice.CreditCardID, paidAmount)
		if err != nil {
			return fmt.Errorf("error updating credit card limit: %w", err)
		}

		if err := uc.walletRepo.AddBalance(ctx, tx, invoice.WalletID, -paidAmount); err != nil {
			return fmt.Errorf("error updating wallet balance: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.Invoice{}, err
	}

	return uc.withAdvancePayment(ctx, result)
}

func buildMovement(invoice domain.Invoice) domain.Movement {
	defaultCreditCardCategoryID := uuid.MustParse("d47cc960-f08d-480e-bf01-f4ec5ddfcb8b")
	date := invoice.DueDate
	if invoice.PaymentDate != nil {
		date = *invoice.PaymentDate
	}

	return domain.Movement{
		ID:          invoice.ID,
		Description: buildCreditCardDescription(invoice.CreditCard.Name),
		Amount:      invoice.Amount,
		Date:        &date,
		UserID:      invoice.UserID,
		IsPaid:      invoice.IsPaid,
		CreditCardInfo: &domain.CreditCardMovement{
			InvoiceID:    invoice.ID,
			CreditCardID: invoice.CreditCardID,
		},
		WalletID:    invoice.WalletID,
		TypePayment: domain.TypePaymentInvoicePayment,
		CategoryID:  &defaultCreditCardCategoryID,
	}
}

func buildMovementWithAmount(invoice domain.Invoice, amount float64) domain.Movement {
	defaultCreditCardCategoryID := uuid.MustParse("d47cc960-f08d-480e-bf01-f4ec5ddfcb8b")
	date := invoice.DueDate
	if invoice.PaymentDate != nil {
		date = *invoice.PaymentDate
	}

	return domain.Movement{
		ID:          invoice.ID,
		Description: buildCreditCardDescription(invoice.CreditCard.Name),
		Amount:      amount,
		Date:        &date,
		UserID:      invoice.UserID,
		IsPaid:      invoice.IsPaid,
		CreditCardInfo: &domain.CreditCardMovement{
			InvoiceID:    invoice.ID,
			CreditCardID: invoice.CreditCardID,
		},
		WalletID:    invoice.WalletID,
		TypePayment: domain.TypePaymentInvoicePayment,
		CategoryID:  &defaultCreditCardCategoryID,
	}
}

func buildRemainderMovement(originalInvoice domain.Invoice, nextInvoice domain.Invoice, remainder float64, date time.Time) domain.Movement {
	defaultCreditCardCategoryID := uuid.MustParse("d47cc960-f08d-480e-bf01-f4ec5ddfcb8b")
	defaultCreditCardRemainderSubCategoryID := uuid.MustParse("3ef4b1a5-6e5d-4f4d-9f0b-2f7a941c4f62")

	return domain.Movement{
		Description: fmt.Sprintf("Remanescente da fatura anterior - %s", originalInvoice.CreditCard.Name),
		Amount:      remainder,
		Date:        &date,
		UserID:      originalInvoice.UserID,
		IsPaid:      false,
		WalletID:    originalInvoice.WalletID,
		CreditCardInfo: &domain.CreditCardMovement{
			InvoiceID:    nextInvoice.ID,
			CreditCardID: nextInvoice.CreditCardID,
		},
		TypePayment:   domain.TypePaymentInvoiceRemainder,
		CategoryID:    &defaultCreditCardCategoryID,
		SubCategoryID: &defaultCreditCardRemainderSubCategoryID,
	}
}

func (uc Invoice) RecalculateInvoice(ctx context.Context, invoiceID uuid.UUID) (domain.Invoice, error) {
	current, err := uc.repo.FindByID(ctx, invoiceID)
	if err != nil {
		return domain.Invoice{}, fmt.Errorf("error finding invoice: %w", err)
	}

	if current.IsPaid {
		return domain.Invoice{}, ErrInvoiceCannotModify
	}

	var result domain.Invoice
	err = uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		invoice, err := uc.repo.FindByIDForUpdate(ctx, tx, invoiceID)
		if err != nil {
			return fmt.Errorf("error finding invoice: %w", err)
		}
		if invoice.IsPaid {
			return ErrInvoiceCannotModify
		}

		movements, err := uc.movementRepo.FindByInvoiceID(ctx, invoiceID)
		if err != nil {
			return fmt.Errorf("error finding movements by invoice: %w", err)
		}

		var expectedAmount float64
		for _, mov := range movements {
			expectedAmount += mov.Amount
		}

		diff := expectedAmount - invoice.Amount
		if diff == 0 {
			result = invoice
			return nil
		}

		updatedInvoice, err := uc.repo.AddAmount(ctx, tx, invoiceID, diff)
		if err != nil {
			return fmt.Errorf("error updating invoice amount: %w", err)
		}
		result = updatedInvoice

		_, err = uc.creditCardRepo.UpdateLimitDelta(ctx, tx, *invoice.CreditCardID, diff)
		if err != nil {
			return fmt.Errorf("error updating credit card limit: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.Invoice{}, err
	}

	return uc.withAdvancePayment(ctx, result)
}
