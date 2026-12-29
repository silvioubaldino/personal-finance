package usecase

import (
	"errors"

	"personal-finance/internal/domain"
)

var (
	ErrImportInProgress              = errors.New("another import for this account is still running")
	ErrEstimateAlreadyExists         = errors.New("estimate already exists for this month")
	ErrSubCategoryNotInEstimate      = errors.New("sub category does not belong to the estimate category")
	ErrDateRequired                  = errors.New("date must be informed")
	ErrMovementAlreadyPaid           = errors.New("movement already paid")
	ErrMovementNotPaid               = errors.New("movement is not paid")
	ErrCreditMovementShouldNotBePaid = errors.New("credit movement should not be paid")
	ErrInvoiceAlreadyPaid            = errors.New("invoice already paid")
	ErrInvoiceNotPaid                = errors.New("invoice is not paid")
	ErrInvoiceCannotModify           = errors.New("cannot modify movements for paid invoice")
	ErrInvoiceNotFound               = errors.New("invoice not found")
	ErrInvalidClosingDay             = errors.New("closing day must be between 1 and 31")
	ErrInvalidDueDay                 = errors.New("due day must be between 1 and 31")
	ErrInvalidCreditLimit            = errors.New("credit limit must be positive")
	ErrInvalidColor                  = errors.New("invalid color format")
	ErrCreditCardNoDefaultWallet     = errors.New("credit card must have a default wallet")
	ErrCreditCardPay                 = errors.New("credit card should`n be paid")
	ErrUnsupportedMovementTypeV2     = errors.New("unsupported movement type for V2 endpoint")
	ErrInvalidPaymentAmount          = errors.New("payment amount must be between invoice amount and zero")

	ErrAdvanceInvoiceAlreadyPaid       = errors.New("invoice already paid")
	ErrInvalidAdvancePaymentAmount     = errors.New("advance payment amount must be informed")
	ErrAdvancePaymentSettlesInvoice    = errors.New("advance payment must be lower than the invoice remaining amount; use pay to settle it")
	ErrAdvancePaymentAfterDueDate      = errors.New("advance payment date cannot be after the invoice due date")
	ErrAdvancePaymentNotFound          = errors.New("advance payment not found for this invoice")
	ErrInvoiceWithoutWallet            = errors.New("invoice has no default wallet and no wallet was informed")
	ErrSameWalletTransfer              = errors.New("origin and destination wallets must be different")
	ErrInvalidTransferAmount           = errors.New("transfer amount must be positive")
	ErrMovementNotInternalTransfer     = errors.New("movement is not an internal transfer")
	ErrTransferPairNotFound            = errors.New("transfer pair not found")
	ErrTransferPairMismatch            = errors.New("pair_id does not match movement pair")
	ErrTransferMustUsePairEndpoint     = errors.New("internal transfer movements must be updated, deleted or settled via the transfer endpoint")
	ErrTransferPairInconsistentPayment = errors.New("internal transfer pair has legs with different payment states")
	ErrLanguageRequired                = errors.New("language is required")
	ErrInvalidLanguageFormat           = errors.New("language must be in BCP47 format")
	ErrCurrencyRequired                = errors.New("currency is required")
	ErrInvalidCurrencyFormat           = errors.New("currency must be ISO 4217 format")
	ErrTermVersionRequired             = errors.New("term_version is required")
	ErrEmptyToken                      = errors.New("token is empty")
	ErrInvalidPlatform                 = errors.New("invalid platform")

	ErrUnauthorized           = errors.New("unauthorized")
	ErrForbidden              = errors.New("forbidden")
	ErrWalletLimitReached     = errors.New("wallet limit reached for your plan")
	ErrCreditCardLimitReached = errors.New("credit card limit reached for your plan")
	ErrMovementLimitReached   = errors.New("movement limit reached for your plan this month")
	ErrRecurrenceLimitReached = errors.New("recurrence limit reached for your plan this month")
	ErrInvalidPlan            = errors.New("invalid plan")
	ErrInvalidRole            = errors.New("invalid role")

	ErrInvalidWebhookSignature  = errors.New("invalid webhook signature")
	ErrMercadoPagoGateway       = errors.New("mercado pago gateway error")
	ErrMPCrossCountry           = errors.New("mercado pago cross-country restriction")
	ErrRevenueCatWebhook        = errors.New("revenuecat webhook error")
	ErrSubscriptionPlanNotFound = errors.New("subscription plan not found")
	ErrInvalidFrequencyType     = errors.New("invalid frequency_type: must be one of [months, days]")
	ErrStripeGateway            = errors.New("stripe gateway error")
	ErrSubscriptionNotFound     = errors.New("active subscription not found")
	ErrStripePriceNotConfigured = errors.New("plan has no stripe price configured")
)

// errFrozenPurchase sinaliza (409) que a compra de cartão pertence a uma fatura já paga
// e, portanto, não pode ser alterada nem removida até o pagamento da fatura ser revertido.
func errFrozenPurchase() error {
	return domain.WrapConflict(ErrInvoiceCannotModify, "credit card purchase is frozen")
}
