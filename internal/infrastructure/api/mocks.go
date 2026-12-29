package api

import (
	"context"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
)

type MockMovementUseCase struct {
	mock.Mock
}

func (m *MockMovementUseCase) Add(ctx context.Context, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(ctx, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementUseCase) FindByPeriod(ctx context.Context, period domain.Period) (domain.PeriodData, error) {
	args := m.Called(ctx, period)
	return args.Get(0).(domain.PeriodData), args.Error(1)
}

func (m *MockMovementUseCase) Pay(ctx context.Context, id uuid.UUID, date time.Time) (domain.Movement, error) {
	args := m.Called(ctx, id, date)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementUseCase) RevertPay(ctx context.Context, id uuid.UUID) (domain.Movement, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementUseCase) UpdateOne(ctx context.Context, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(ctx, id, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementUseCase) UpdateAllNext(ctx context.Context, id uuid.UUID, movement domain.Movement) (domain.Movement, error) {
	args := m.Called(ctx, id, movement)
	return args.Get(0).(domain.Movement), args.Error(1)
}

func (m *MockMovementUseCase) DeleteOne(ctx context.Context, id uuid.UUID, date time.Time) error {
	args := m.Called(ctx, id, date)
	return args.Error(0)
}

func (m *MockMovementUseCase) DeleteAllNext(ctx context.Context, id uuid.UUID, date time.Time) error {
	args := m.Called(ctx, id, date)
	return args.Error(0)
}

type MockCreditCardUseCase struct {
	mock.Mock
}

func (m *MockCreditCardUseCase) Add(ctx context.Context, creditCard domain.CreditCard) (domain.CreditCard, error) {
	args := m.Called(ctx, creditCard)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardUseCase) FindAll(ctx context.Context) ([]domain.CreditCard, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardUseCase) FindByID(ctx context.Context, id uuid.UUID) (domain.CreditCard, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardUseCase) Update(ctx context.Context, id uuid.UUID, creditCard domain.CreditCard) (domain.CreditCard, error) {
	args := m.Called(ctx, id, creditCard)
	return args.Get(0).(domain.CreditCard), args.Error(1)
}

func (m *MockCreditCardUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockCreditCardUseCase) FindWithOpenInvoices(ctx context.Context) ([]domain.CreditCardWithOpenInvoices, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.CreditCardWithOpenInvoices), args.Error(1)
}

type MockInvoiceUseCase struct {
	mock.Mock
}

func (m *MockInvoiceUseCase) FindDetailedInvoicesByPeriod(ctx context.Context, period domain.Period) ([]domain.DetailedInvoice, error) {
	args := m.Called(ctx, period)
	return args.Get(0).([]domain.DetailedInvoice), args.Error(1)
}

func (m *MockInvoiceUseCase) FindByMonth(_ context.Context, date time.Time) ([]domain.Invoice, error) {
	args := m.Called(date)
	return args.Get(0).([]domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) Pay(ctx context.Context, id uuid.UUID, walletID uuid.UUID, paymentDate *time.Time, amount *money.Cents) (domain.Invoice, error) {
	args := m.Called(ctx, id, walletID, paymentDate, amount)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) RevertPayment(ctx context.Context, id uuid.UUID) (domain.Invoice, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) AdvancePayment(ctx context.Context, id uuid.UUID, input usecase.AdvancePaymentInput) (domain.Invoice, error) {
	args := m.Called(ctx, id, input)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) RevertAdvancePayment(ctx context.Context, id, movementID uuid.UUID) (domain.Invoice, error) {
	args := m.Called(ctx, id, movementID)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

func (m *MockInvoiceUseCase) RecalculateInvoice(ctx context.Context, invoiceID uuid.UUID) (domain.Invoice, error) {
	args := m.Called(ctx, invoiceID)
	return args.Get(0).(domain.Invoice), args.Error(1)
}

type MockUserUseCase struct {
	mock.Mock
}

func (m *MockUserUseCase) Get(ctx context.Context) (domain.User, error) {
	args := m.Called(ctx)
	return args.Get(0).(domain.User), args.Error(1)
}

func (m *MockUserUseCase) Update(ctx context.Context, input usecase.UserInput) (domain.User, error) {
	args := m.Called(ctx, input)
	return args.Get(0).(domain.User), args.Error(1)
}

type MockDeviceUseCase struct {
	mock.Mock
}

func (m *MockDeviceUseCase) Upsert(ctx context.Context, input usecase.DeviceInput) (domain.Device, error) {
	args := m.Called(ctx, input)
	return args.Get(0).(domain.Device), args.Error(1)
}

func (m *MockDeviceUseCase) List(ctx context.Context) ([]domain.Device, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domain.Device), args.Error(1)
}

func (m *MockDeviceUseCase) Delete(ctx context.Context, token string) error {
	args := m.Called(ctx, token)
	return args.Error(0)
}

type MockTelemetryUseCase struct {
	mock.Mock
}

func (m *MockTelemetryUseCase) Ingest(ctx context.Context, input usecase.TelemetryBatchInput) {
	m.Called(ctx, input)
}
