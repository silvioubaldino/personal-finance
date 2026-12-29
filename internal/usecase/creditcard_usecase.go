package usecase

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"regexp"
	"slices"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository/transaction"
	"personal-finance/pkg/clock"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CreditCardRepository interface {
	Add(ctx context.Context, tx *gorm.DB, creditCard domain.CreditCard) (domain.CreditCard, error)
	FindAll(ctx context.Context) ([]domain.CreditCard, error)
	FindByID(ctx context.Context, id uuid.UUID) (domain.CreditCard, error)
	FindNameByID(ctx context.Context, id uuid.UUID) (string, error)
	Update(ctx context.Context, tx *gorm.DB, id uuid.UUID, creditCard domain.CreditCard) (domain.CreditCard, error)
	UpdateLimitDelta(ctx context.Context, tx *gorm.DB, id uuid.UUID, delta money.Cents) (domain.CreditCard, error)
	Delete(ctx context.Context, tx *gorm.DB, id uuid.UUID) error
}

type CreditCard struct {
	repo            CreditCardRepository
	invoiceRepo     InvoiceRepository
	advanceRepo     advancePaymentFinder
	txManager       transaction.Manager
	limitsValidator PlanLimitsValidatorInterface
}

var saoPaulo = loadSaoPaulo()

func loadSaoPaulo() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.FixedZone("BRT", -3*60*60)
	}
	return loc
}

func NewCreditCard(repo CreditCardRepository, invoiceRepo InvoiceRepository, advanceRepo advancePaymentFinder, txManager transaction.Manager, limitsValidator PlanLimitsValidatorInterface) CreditCard {
	return CreditCard{
		repo:            repo,
		invoiceRepo:     invoiceRepo,
		advanceRepo:     advanceRepo,
		txManager:       txManager,
		limitsValidator: limitsValidator,
	}
}

func (uc CreditCard) validateCreditCard(creditCard domain.CreditCard) error {
	if creditCard.ClosingDay < 1 || creditCard.ClosingDay > 31 {
		return ErrInvalidClosingDay
	}

	if creditCard.DueDay < 1 || creditCard.DueDay > 31 {
		return ErrInvalidDueDay
	}

	if creditCard.CreditLimit < 0 {
		return ErrInvalidCreditLimit
	}

	if creditCard.Color != "" {
		match, _ := regexp.MatchString(`^#[0-9a-fA-F]{6}$`, creditCard.Color)
		if !match {
			return ErrInvalidColor
		}
	}

	if creditCard.DefaultWalletID == nil {
		return ErrCreditCardNoDefaultWallet
	}

	return nil
}

func (uc CreditCard) Add(ctx context.Context, creditCard domain.CreditCard) (domain.CreditCard, error) {
	if uc.limitsValidator != nil {
		if err := uc.limitsValidator.ValidateCreditCardCreation(ctx); err != nil {
			return domain.CreditCard{}, err
		}
	}

	if err := uc.validateCreditCard(creditCard); err != nil {
		return domain.CreditCard{}, err
	}

	var result domain.CreditCard
	err := uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		createdCreditCard, err := uc.repo.Add(ctx, tx, creditCard)
		if err != nil {
			return fmt.Errorf("error adding credit card: %w", err)
		}
		result = createdCreditCard
		return nil
	})

	if err != nil {
		return domain.CreditCard{}, err
	}

	return result, nil
}

func (uc CreditCard) FindAll(ctx context.Context) ([]domain.CreditCard, error) {
	result, err := uc.repo.FindAll(ctx)
	if err != nil {
		return []domain.CreditCard{}, fmt.Errorf("error finding credit cards: %w", err)
	}
	return result, nil
}

func (uc CreditCard) FindByID(ctx context.Context, id uuid.UUID) (domain.CreditCard, error) {
	result, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return domain.CreditCard{}, fmt.Errorf("error finding credit card: %w", err)
	}
	return result, nil
}

func (uc CreditCard) FindWithOpenInvoices(ctx context.Context) ([]domain.CreditCardWithOpenInvoices, error) {
	creditCards, err := uc.repo.FindAll(ctx)
	if err != nil {
		return []domain.CreditCardWithOpenInvoices{}, fmt.Errorf("error finding credit cards with open invoices: %w", err)
	}

	now := clock.Now(ctx).In(saoPaulo)
	currentMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	creditCardsWithOpenInvoices := make([]domain.CreditCardWithOpenInvoices, len(creditCards))
	for i, creditCard := range creditCards {
		unpaid, err := uc.invoiceRepo.FindOpenByCreditCard(ctx, *creditCard.ID)
		if err != nil {
			return []domain.CreditCardWithOpenInvoices{}, fmt.Errorf("error finding open invoices by credit card id: %w", err)
		}
		openInvoices := make([]domain.Invoice, 0, len(unpaid))
		for _, invoice := range unpaid {
			if !dueDateOf(invoice).Before(currentMonth) {
				openInvoices = append(openInvoices, invoice)
			}
		}
		slices.SortFunc(openInvoices, func(a, b domain.Invoice) int { return a.DueDate.Compare(b.DueDate) })
		openInvoices, err = withAdvancePayments(ctx, uc.advanceRepo, openInvoices)
		if err != nil {
			return []domain.CreditCardWithOpenInvoices{}, err
		}
		creditCardsWithOpenInvoices[i] = domain.CreditCardWithOpenInvoices{
			CreditCard:   creditCard,
			OpenInvoices: openInvoices,
		}
	}

	return creditCardsWithOpenInvoices, nil
}

func dueDateOf(invoice domain.Invoice) time.Time {
	y, m, d := invoice.DueDate.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (uc CreditCard) Update(ctx context.Context, id uuid.UUID, creditCard domain.CreditCard) (domain.CreditCard, error) {
	validated := creditCard
	if creditCard.CreditLimit < 0 {
		current, err := uc.repo.FindByID(ctx, id)
		if err != nil {
			return domain.CreditCard{}, fmt.Errorf("error finding credit card: %w", err)
		}
		if current.CreditLimit == creditCard.CreditLimit {
			validated.CreditLimit = 0
		}
	}

	if err := uc.validateCreditCard(validated); err != nil {
		return domain.CreditCard{}, err
	}

	var result domain.CreditCard
	err := uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		updatedCreditCard, err := uc.repo.Update(ctx, tx, id, creditCard)
		if err != nil {
			return fmt.Errorf("error updating credit card: %w", err)
		}
		result = updatedCreditCard
		return nil
	})

	if err != nil {
		return domain.CreditCard{}, err
	}

	return result, nil
}

func (uc CreditCard) Delete(ctx context.Context, id uuid.UUID) error {
	err := uc.txManager.WithTransaction(ctx, func(tx *gorm.DB) error {
		if err := uc.repo.Delete(ctx, tx, id); err != nil {
			return fmt.Errorf("error deleting credit card: %w", err)
		}
		return nil
	})

	if err != nil {
		return err
	}

	return nil
}
