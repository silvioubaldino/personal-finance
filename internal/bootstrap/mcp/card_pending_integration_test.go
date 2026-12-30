package mcp

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Caracterização das pendências da SPEC-021 (U-136): os testes registram o comportamento atual.
// Quem corrigir um item inverte a asserção correspondente.

func (f *wfix) todayPeriod() map[string]any {
	return map[string]any{"from": f.today, "to": f.today}
}

func (f *wfix) dueDate() time.Time {
	f.t.Helper()
	var due time.Time
	require.NoError(f.t, f.db.Raw(`SELECT due_date FROM invoices WHERE credit_card_id = ?`, f.card).Scan(&due).Error)
	return due
}

func (f *wfix) invoiceID() string {
	f.t.Helper()
	var id string
	require.NoError(f.t, f.db.Raw(`SELECT id::text FROM invoices WHERE credit_card_id = ?`, f.card).Scan(&id).Error)
	return id
}

func TestIntegration_CardPending_ListMovementsOmitsItemOfInvoiceDueOutsidePeriod(t *testing.T) {
	// Arrange
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.cardMovement(token, "COMPRA", 40, false)

	// Act
	list := f.mustTool(token, "list_movements", f.todayPeriod())
	untilDue := f.mustTool(token, "list_movements", map[string]any{"from": f.today, "to": f.dueDate().Format("2006-01-02")})

	// Assert
	assert.Empty(t, list.Out["movements"])
	assert.Len(t, untilDue.Out["movements"], 1)
}

func TestIntegration_CardPending_InvoiceWithCreditLooksLikeDebt(t *testing.T) {
	// Arrange
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.cardMovement(token, "COMPRA", 40, false)

	// Act
	prep := f.mustTool(token, "prepare_invoice_import", map[string]any{
		"credit_card_id": f.card.String(),
		"lines":          []any{f.invLine("ESTORNO", 80, "is_income", true, "category_id", f.catFood.String())},
	})
	require.False(t, f.confirm(token, prep).IsError)
	invoice := f.mustTool(token, "get_invoice", map[string]any{"id": f.invoiceID()}).Out["invoice"].(map[string]any)

	// Assert
	assert.Equal(t, 40.0, f.invoiceTotal())
	assert.Equal(t, 40.0, invoice["amount"])
	assert.Equal(t, 40.0, invoice["remaining_amount"])
	for _, effect := range changeAfters(prep) {
		assert.NotContains(t, effect, "Total da fatura")
	}
	t.Log(prep.Out["effects"])
}

func TestIntegration_CardPending_NetRefundShowsAsSpending(t *testing.T) {
	// Arrange
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.cardMovement(token, "ESTORNO", 40, true)
	due := f.dueDate()
	day := due.Format("2006-01-02")
	period := map[string]any{"from": day, "to": day}

	// summary e spending só contam item pago; estimates conta também o pendente
	f.exec(`UPDATE movements SET is_paid = true WHERE user_id = ?`, wUser)

	// Act
	summary := f.mustTool(token, "get_financial_summary", period)
	spending := f.mustTool(token, "get_spending_by_category", period)
	estimates := f.mustTool(token, "get_estimates", map[string]any{"month": int(due.Month()), "year": due.Year()})

	// Assert
	assert.Equal(t, 40.0, summary.Out["total_expense"])
	require.Len(t, spending.Out["categories"], 1)
	assert.Equal(t, 40.0, spending.Out["categories"].([]any)[0].(map[string]any)["total"])
	assert.Equal(t, 40.0, estimates.Out["expense_realized"])
}

func TestIntegration_CardPending_IncomeCategoryCreatesCredit(t *testing.T) {
	// Arrange
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	// Act
	prep := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "Compra", "amount": 40, "date": f.today,
		"category_id": f.catSalary.String(), "credit_card_id": f.card.String(),
	}}})
	res := f.confirm(token, prep)

	// Assert
	require.False(t, res.IsError, res.Message)
	assert.Equal(t, 40.0, f.invoiceTotal())
}

func TestIntegration_CardPending_PurchaseWarnsAsDuplicateOfRefund(t *testing.T) {
	// Arrange
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.cardMovement(token, "ESTORNO", 40, true)

	// Act
	prep := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "Compra", "amount": 40, "date": f.today,
		"category_id": f.catFood.String(), "credit_card_id": f.card.String(),
	}}})

	// Assert
	warnings, _ := prep.Out["warnings"].([]any)
	require.Len(t, warnings, 1)
	assert.True(t, strings.HasPrefix(warnings[0].(string), `Possível duplicata: já existe "ESTORNO"`), warnings[0])
}
