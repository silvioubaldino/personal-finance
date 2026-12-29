package mcp

import (
	"testing"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f *wfix) cardMovement(token, desc string, amount float64, isIncome bool) string {
	f.t.Helper()
	res := f.confirm(token, f.invoiceImport(token, nil,
		f.invLine(desc, amount, "is_income", isIncome, "category_id", f.catFood.String())))
	require.False(f.t, res.IsError, res.Message)
	return res.Out["entity_ids"].([]any)[0].(string)
}

func (f *wfix) movementAmount(id string) float64 {
	f.t.Helper()
	var amount float64
	require.NoError(f.t, f.db.Raw(`SELECT amount FROM movements WHERE id = ?`, uuid.MustParse(id)).Scan(&amount).Error)
	return amount
}

func (f *wfix) invoiceTotal() float64 {
	f.t.Helper()
	var amount float64
	require.NoError(f.t, f.db.Raw(`SELECT COALESCE(SUM(amount), 0) FROM invoices WHERE credit_card_id = ?`, f.card).Scan(&amount).Error)
	return amount
}

type cardState struct {
	amount, invoice, limit float64
}

func (f *wfix) cardState(id string) cardState {
	f.t.Helper()
	return cardState{amount: f.movementAmount(id), invoice: f.invoiceTotal(), limit: f.cardLimit()}
}

func (f *wfix) expenseCategory(name string) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO categories(id, description, is_income, user_id) VALUES (?, ?, false, ?)`, id, name, wUser)
	return id
}

func TestIntegration_Writes_UpdateCardMovementKeepsDirection(t *testing.T) {
	type (
		input struct {
			isIncome bool
			category uuid.UUID
			change   func(f *wfix) map[string]any
		}
		expected struct {
			before, after cardState
			effects       int
			kind          string
		}
	)
	var (
		description = func(*wfix) map[string]any { return map[string]any{"description": "Texto novo"} }
		amount      = func(*wfix) map[string]any { return map[string]any{"amount": 55} }
		date        = func(f *wfix) map[string]any { return map[string]any{"date": f.yesterday} }
		category    = func(f *wfix) map[string]any {
			return map[string]any{"category_id": f.expenseCategory("Mercado").String()}
		}
		refund   = cardState{amount: 40, invoice: 40, limit: 5040}
		purchase = cardState{amount: -40, invoice: -40, limit: 4960}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should keep the credit when only the refund description changes": {
			input:    input{isIncome: true, change: description},
			expected: expected{before: refund, after: refund, kind: "Alterar crédito no cartão"},
		},
		"should adjust invoice and limit by the difference when the refund amount changes": {
			input:    input{isIncome: true, change: amount},
			expected: expected{before: refund, after: cardState{amount: 55, invoice: 55, limit: 5055}, effects: 2, kind: "Alterar crédito no cartão"},
		},
		"should keep the credit when the refund date changes": {
			input:    input{isIncome: true, change: date},
			expected: expected{before: refund, after: refund, kind: "Alterar crédito no cartão"},
		},
		"should keep the credit when the refund moves to another expense category": {
			input:    input{isIncome: true, change: category},
			expected: expected{before: refund, after: refund, kind: "Alterar crédito no cartão"},
		},
		"should keep the credit when the refund leaves the uncategorized income category": {
			input:    input{isIncome: true, category: uuid.MustParse(domain.UncategorizedIncomeCategoryID), change: category},
			expected: expected{before: refund, after: refund, kind: "Alterar crédito no cartão"},
		},
		"should keep the credit when a refund in the uncategorized income category changes description": {
			input:    input{isIncome: true, category: uuid.MustParse(domain.UncategorizedIncomeCategoryID), change: description},
			expected: expected{before: refund, after: refund, kind: "Alterar crédito no cartão"},
		},
		"should keep the debit when only the purchase description changes": {
			input:    input{change: description},
			expected: expected{before: purchase, after: purchase, kind: "Alterar despesa"},
		},
		"should adjust invoice and limit by the difference when the purchase amount changes": {
			input:    input{change: amount},
			expected: expected{before: purchase, after: cardState{amount: -55, invoice: -55, limit: 4945}, effects: 2, kind: "Alterar despesa"},
		},
		"should keep the debit when the purchase moves to another expense category": {
			input:    input{change: category},
			expected: expected{before: purchase, after: purchase, kind: "Alterar despesa"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var (
				f     = newWFix(t)
				token = f.connect(wUser, "finance:read", "finance:write")
				id    = f.cardMovement(token, "LINHA DA FATURA", 40, tc.input.isIncome)
			)
			f.exec(`UPDATE movements SET category_id = ? WHERE id = ? AND ?::uuid <> ?::uuid`, tc.input.category, id, tc.input.category, uuid.Nil)
			args := withField(tc.input.change(f), "movement_id", id)
			before := f.cardState(id)

			// Act
			prep := f.mustTool(token, "prepare_movement_update", args)
			previewed := f.cardState(id)
			res := f.confirm(token, prep)

			// Assert
			require.False(t, res.IsError, res.Message)
			assert.Equal(t, tc.expected.before, before)
			assert.Equal(t, tc.expected.before, previewed)
			assert.Equal(t, tc.expected.after, f.cardState(id))
			effects, _ := prep.Out["effects"].([]any)
			assert.Len(t, effects, tc.expected.effects)
			assert.Contains(t, prep.Out["summary"], tc.expected.kind)
		})
	}
}

func TestIntegration_Writes_UpdateCardMovementRefusals(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	refund := f.cardMovement(token, "ESTORNO", 40, true)
	purchase := f.cardMovement(token, "COMPRA", 30, false)
	message := "no cartão, category_id deve ser de despesa, também em estorno"
	walletMessage := "compras no cartão não aceitam wallet_id nem is_paid"

	tests := map[string]struct {
		// input
		args map[string]any
		// expected
		message string
	}{
		"should refuse an income category when the item is a purchase": {
			args: map[string]any{"movement_id": purchase, "category_id": f.catSalary.String()}, message: message,
		},
		"should refuse an income category when the item is a refund": {
			args: map[string]any{"movement_id": refund, "category_id": f.catSalary.String()}, message: message,
		},
		"should refuse a wallet when the item is a refund": {
			args: map[string]any{"movement_id": refund, "wallet_id": f.w1.String()}, message: walletMessage,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Act
			res := f.tool(token, "prepare_movement_update", tc.args)

			// Assert
			assert.True(t, res.IsError)
			assert.Equal(t, "invalid_input", res.Code)
			assert.Contains(t, res.Message, tc.message)
			assert.Equal(t, cardState{amount: 40, invoice: 10, limit: 5010}, f.cardState(refund))
		})
	}
}

func TestIntegration_Reads_CardMovementDirection(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	ids := map[string]string{
		"refund":   f.cardMovement(token, "ESTORNO", 40, true),
		"purchase": f.cardMovement(token, "COMPRA", 30, false),
		"wallet":   f.confirm(token, f.prepareLunch(token, 20)).Out["entity_ids"].([]any)[0].(string),
	}
	invoiceID := f.mustTool(token, "get_movement", map[string]any{"id": ids["refund"]}).Out["movement"].(map[string]any)["invoice_id"]
	direction := func(items any) map[string]bool {
		out := map[string]bool{}
		for _, item := range items.([]any) {
			m := item.(map[string]any)
			out[m["id"].(string)] = m["is_income"].(bool)
		}
		return out
	}

	listed := f.mustTool(token, "list_movements", map[string]any{"from": f.yesterday, "to": time.Now().AddDate(0, 0, 70).Format(time.DateOnly)})
	invoice := f.mustTool(token, "get_invoice", map[string]any{"id": invoiceID})
	single := map[string]bool{}
	for _, id := range ids {
		single[id] = f.mustTool(token, "get_movement", map[string]any{"id": id}).Out["movement"].(map[string]any)["is_income"].(bool)
	}

	all := map[string]bool{ids["refund"]: true, ids["purchase"]: false, ids["wallet"]: false}
	assert.Equal(t, all, direction(listed.Out["movements"]))
	assert.Equal(t, all, single)
	assert.Equal(t, map[string]bool{ids["refund"]: true, ids["purchase"]: false}, direction(invoice.Out["invoice"].(map[string]any)["movements"]))
}

func TestIntegration_Writes_WalletMovementFollowsCategory(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	id := f.confirm(token, f.prepareLunch(token, 40)).Out["entity_ids"].([]any)[0].(string)
	require.Equal(t, []float64{-40, 960}, []float64{f.movementAmount(id), f.balance(f.w1)})

	res := f.confirm(token, f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": id, "category_id": f.catSalary.String()}))

	require.False(t, res.IsError, res.Message)
	assert.Equal(t, []float64{40, 1040}, []float64{f.movementAmount(id), f.balance(f.w1)})
}

func TestIntegration_Writes_RefundEditInActivity(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	id := f.cardMovement(token, "ESTORNO", 40, true)

	res := f.confirm(token, f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": id, "amount": 55}))

	require.False(t, res.IsError, res.Message)
	var row struct {
		Summary string
		Before  float64
		After   float64
	}
	require.NoError(t, f.db.Raw(`SELECT summary, (before->>'amount')::float AS before, (after->>'amount')::float AS after
		FROM mcp_writes WHERE tool = 'prepare_movement_update' AND status = 'committed' AND ? = ANY(entity_ids)`, id).Scan(&row).Error)
	assert.Equal(t, []float64{40, 55}, []float64{row.Before, row.After})
	assert.Contains(t, row.Summary, "Alterar crédito no cartão")
}
