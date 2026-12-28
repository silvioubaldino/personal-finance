package api

import (
	"context"
	"net/http"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
)

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Type    string `json:"type,omitempty"` // machine-readable discriminator for clients
}

type errorResponse struct {
	Error apiError `json:"error"`
}

func HandleErr(c *gin.Context, ctx context.Context, err error) {
	log.ErrorContext(ctx, "error handled", log.Err(err))

	responseErr := toAPIError(err)
	c.JSON(responseErr.Error.Code, responseErr)
}

func toAPIError(err error) errorResponse {
	switch {
	case domain.Is(err, usecase.ErrAdvanceInvoiceAlreadyPaid):
		return newErrorResponseTyped(http.StatusConflict, "Invoice is already paid", "invoice_already_paid")

	case domain.Is(err, usecase.ErrInvalidAdvancePaymentAmount):
		return newErrorResponseTyped(http.StatusUnprocessableEntity, "Payment amount must be informed", "invalid_payment_amount")

	case domain.Is(err, usecase.ErrAdvancePaymentSettlesInvoice):
		return newErrorResponseTyped(http.StatusUnprocessableEntity,
			"Advance payment must be lower than the remaining amount. Use pay to settle the invoice.",
			"advance_payment_settles_invoice")

	case domain.Is(err, usecase.ErrAdvancePaymentAfterDueDate):
		return newErrorResponseTyped(http.StatusUnprocessableEntity,
			"Advance payment date cannot be after the invoice due date",
			"advance_payment_after_due_date")

	case domain.Is(err, usecase.ErrAdvancePaymentNotFound):
		return newErrorResponseTyped(http.StatusNotFound, "Advance payment not found", "advance_payment_not_found")

	case domain.Is(err, domain.ErrNotFound),
		domain.Is(err, repository.ErrMovementNotFound),
		domain.Is(err, repository.ErrRecurrentMovementNotFound),
		domain.Is(err, repository.ErrWalletNotFound),
		domain.Is(err, repository.ErrInvoiceNotFound),
		domain.Is(err, repository.ErrCategoryNotFound),
		domain.Is(err, repository.ErrSubCategoryNotFound),
		domain.Is(err, repository.ErrDeviceNotFound),
		domain.Is(err, usecase.ErrSubscriptionPlanNotFound),
		domain.Is(err, usecase.ErrTransferPairNotFound):
		return newErrorResponse(http.StatusNotFound, "Resource not found")

	case domain.Is(err, domain.ErrInvalidInput),
		domain.Is(err, repository.ErrInvalidMovementData),
		domain.Is(err, repository.ErrInvalidRecurrentMovementData),
		domain.Is(err, repository.ErrInvalidWalletData),
		domain.Is(err, usecase.ErrEmptyToken),
		domain.Is(err, usecase.ErrInvalidPlatform),
		domain.Is(err, usecase.ErrInvalidPlan),
		domain.Is(err, usecase.ErrInvalidRole),
		domain.Is(err, usecase.ErrInvalidWebhookSignature),
		domain.Is(err, usecase.ErrRevenueCatWebhook),
		domain.Is(err, usecase.ErrSameWalletTransfer),
		domain.Is(err, usecase.ErrInvalidTransferAmount),
		domain.Is(err, usecase.ErrDateRequired),
		domain.Is(err, usecase.ErrMovementNotInternalTransfer),
		domain.Is(err, usecase.ErrTransferPairMismatch),
		domain.Is(err, usecase.ErrTransferMustUsePairEndpoint):
		return newErrorResponse(http.StatusBadRequest, "Invalid data provided")

	case domain.Is(err, usecase.ErrInvalidFrequencyType),
		domain.Is(err, usecase.ErrCreditCardNoDefaultWallet),
		domain.Is(err, usecase.ErrInvoiceWithoutWallet):
		return newErrorResponse(http.StatusBadRequest, err.Error())

	case domain.Is(err, domain.ErrUnauthorized),
		domain.Is(err, usecase.ErrUnauthorized):
		return newErrorResponse(http.StatusUnauthorized, "Authentication required")

	// ErrInsufficientCreditLimit é o estouro do limite do próprio cartão (o "403,
	// ErrCreditCardLimitReached" do AYD-004): sem este caso caía no 500 genérico.
	// Não se confunde com ErrCreditCardLimitReached, que é o teto de cartões do
	// plano do usuário.
	case domain.Is(err, usecase.ErrForbidden),
		domain.Is(err, usecase.ErrWalletLimitReached),
		domain.Is(err, usecase.ErrCreditCardLimitReached),
		domain.Is(err, usecase.ErrInsufficientCreditLimit),
		domain.Is(err, usecase.ErrMovementLimitReached),
		domain.Is(err, usecase.ErrRecurrenceLimitReached):
		return newErrorResponse(http.StatusForbidden, err.Error())

	case domain.Is(err, usecase.ErrMPCrossCountry):
		return newErrorResponse(http.StatusUnprocessableEntity, "Mercado Pago subscriptions are only available for accounts registered in the same country as our payment provider. Please use another payment method.")

	case domain.Is(err, domain.ErrWalletInsufficient),
		domain.Is(err, usecase.ErrInsufficientBalance):
		return newErrorResponse(http.StatusUnprocessableEntity, "Insufficient wallet balance")

	case domain.Is(err, domain.ErrCreditLimitInsufficient):
		return newErrorResponse(http.StatusUnprocessableEntity, "Insufficient credit limit")

	case domain.Is(err, usecase.ErrMovementAlreadyPaid),
		domain.Is(err, usecase.ErrMovementNotPaid),
		domain.Is(err, usecase.ErrTransferPairInconsistentPayment):
		return newErrorResponse(http.StatusConflict, err.Error())

	case domain.Is(err, repository.ErrCategoryHasSubcategories):
		return newErrorResponseTyped(http.StatusConflict,
			"This category has subcategories associated with it. Delete the subcategories first.",
			"category_has_subcategories")

	case domain.Is(err, usecase.ErrImportInProgress):
		return newErrorResponseTyped(http.StatusConflict,
			"Another import for this account is still running. Try again in a moment.",
			"import_in_progress")

	case domain.Is(err, usecase.ErrInvoiceAlreadyPaid):
		return newErrorResponse(http.StatusUnprocessableEntity, "Invoice is already paid")

	case domain.Is(err, repository.ErrCreditCardNotFound):
		return newErrorResponse(http.StatusNotFound, "Credit card not found")

	case domain.Is(err, domain.ErrConflict),
		domain.Is(err, repository.ErrDuplicateMovement),
		domain.Is(err, repository.ErrDuplicateRecurrentMovement),
		domain.Is(err, repository.ErrDuplicateWallet):
		return newErrorResponse(http.StatusConflict, "Resource conflict")

	case domain.Is(err, domain.ErrAgentMemoryCapExceeded):
		return newErrorResponse(http.StatusUnprocessableEntity, "Memory limit reached. Delete stale memories first.")

	case domain.Is(err, domain.ErrAgentPIIDetected):
		return newErrorResponse(http.StatusBadRequest, "Content contains personally identifiable information")

	case domain.Is(err, domain.ErrAgentInvalidMemoryType):
		return newErrorResponse(http.StatusBadRequest, "Invalid memory type")

	case domain.Is(err, domain.ErrAgentMemoryNotFound):
		return newErrorResponse(http.StatusNotFound, "Agent memory not found")

	case domain.Is(err, domain.ErrStatementPasswordRequired):
		return newErrorResponseTyped(http.StatusUnprocessableEntity,
			"This PDF is password protected. Please provide the password.",
			"statement_password_required")

	case domain.Is(err, domain.ErrStatementWrongPassword):
		return newErrorResponseTyped(http.StatusUnprocessableEntity,
			"The password provided is incorrect.",
			"statement_wrong_password")

	case domain.Is(err, domain.ErrTelemetryPayloadTooLarge):
		return newErrorResponse(http.StatusRequestEntityTooLarge, err.Error())

	default:
		return newErrorResponse(http.StatusInternalServerError, "Internal server error")
	}
}

func newErrorResponse(code int, message string) errorResponse {
	return errorResponse{
		Error: apiError{
			Code:    code,
			Message: message,
		},
	}
}

func newErrorResponseTyped(code int, message, errType string) errorResponse {
	return errorResponse{
		Error: apiError{
			Code:    code,
			Message: message,
			Type:    errType,
		},
	}
}
