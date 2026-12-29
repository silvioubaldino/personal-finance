package mcp

import (
	"context"
	"fmt"
	"testing"
	"time"

	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/domain"
	"personal-finance/internal/plataform/authentication"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f *wfix) stmtLine(desc string, amount float64, extra ...any) map[string]any {
	m := map[string]any{"date": f.yesterday, "description": desc, "amount": amount}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i].(string)] = extra[i+1]
	}
	return m
}

func (f *wfix) invLine(desc string, amount float64, extra ...any) map[string]any {
	m := f.stmtLine(desc, amount, extra...)
	m["date"] = f.today
	return m
}

func (f *wfix) statementImport(token string, lines ...map[string]any) toolRes {
	items := make([]any, len(lines))
	for i, l := range lines {
		items[i] = l
	}
	return f.tool(token, "prepare_statement_import", map[string]any{"wallet_id": f.w1.String(), "lines": items})
}

func (f *wfix) invoiceImport(token string, total any, lines ...map[string]any) toolRes {
	items := make([]any, len(lines))
	for i, l := range lines {
		items[i] = l
	}
	args := map[string]any{"credit_card_id": f.card.String(), "lines": items}
	if total != nil {
		args["invoice_total"] = total
	}
	return f.tool(token, "prepare_invoice_import", args)
}

func changeAfters(res toolRes) []string {
	out := []string{}
	for _, c := range res.Out["changes"].([]any) {
		after, _ := c.(map[string]any)["after"].(string)
		out = append(out, after)
	}
	return out
}

func TestIntegration_Import_StatementPreviewConfirmAndRepeat(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.statementImport(token,
		f.stmtLine("UBER TRIP", 23.9, "category_id", f.catFood.String()),
		f.stmtLine("SALARIO ACME", 5000, "is_income", true, "type_payment", "ted"),
	)

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 1000.0, f.balance(f.w1))
	assert.Equal(t, "Importar extrato na carteira Nubank: 2 lançamentos novos (saídas R$ 23,90; entradas R$ 5.000,00).", prep.Out["summary"])
	assert.Equal(t, []string{"Saída R$ 23,90 · Alimentação", "Entrada R$ 5.000,00 · Sem categoria (receita)"}, changeAfters(prep))
	assert.Contains(t, fmt.Sprint(prep.Out["effects"]), "Saldo da carteira Nubank")

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Len(t, res.Out["entity_ids"], 2)
	assert.Equal(t, int64(2), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND is_paid AND idempotency_hash IS NOT NULL`, wUser))
	assert.InDelta(t, 5976.1, f.balance(f.w1), 0.001)
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND type_payment = 'ted' AND amount = 5000`, wUser))

	again := f.statementImport(token, f.stmtLine("UBER TRIP", 23.9, "category_id", f.catFood.String()), f.stmtLine("SALARIO ACME", 5000, "is_income", true))

	require.False(t, again.IsError, again.Message)
	assert.Equal(t, "Importar extrato na carteira Nubank: 0 lançamentos novos (saídas R$ 0,00; entradas R$ 0,00), 2 já importados ignorados.", again.Out["summary"])
	assert.Equal(t, []string{"Ignorada: já importada", "Ignorada: já importada"}, changeAfters(again))
	require.False(t, f.confirm(token, again).IsError)
	assert.Equal(t, int64(2), f.movements(wUser))
}

func TestIntegration_Import_CategoryFromHistoryAndFallback(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.exec(`INSERT INTO movements(id, description, amount, date, wallet_id, category_id, sub_category_id, user_id, is_paid, type_payment)
		VALUES (gen_random_uuid(), 'Padaria do Ze', -12, ?, ?, ?, ?, ?, true, 'debit')`, f.yesterday, f.w1, f.catFood, f.subRestaurant, wUser)

	prep := f.statementImport(token, f.stmtLine("PADARIA DO ZE", 8.5), f.stmtLine("PADARIA DO ZE", 30, "is_income", true), f.stmtLine("Loja nova", 10))

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, []string{"Saída R$ 8,50 · Alimentação › Restaurante", "Entrada R$ 30,00 · Sem categoria (receita)", "Saída R$ 10,00 · Sem categoria"}, changeAfters(prep))
}

func TestIntegration_Import_Validation(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	tooMany := make([]map[string]any, 101)
	for i := range tooMany {
		tooMany[i] = f.stmtLine(fmt.Sprintf("Linha %d", i), 1)
	}

	tests := map[string]struct {
		res  toolRes
		code string
		msg  string
	}{
		"category against direction": {f.statementImport(token, f.stmtLine("A", 1), f.stmtLine("B", 1, "category_id", f.catSalary.String())), "invalid_input", "lines[1]"},
		"future date in a statement": {f.statementImport(token, withField(f.stmtLine("A", 1), "date", "2099-01-01")), "invalid_input", "futura"},
		"bad payment type":           {f.statementImport(token, f.stmtLine("A", 1, "type_payment", "boleto")), "invalid_input", "type_payment"},
		"foreign category":           {f.statementImport(token, f.stmtLine("A", 1, "category_id", f.foeCat.String())), "not_found", ""},
		"more than 100 lines":        {f.statementImport(token, tooMany...), "invalid_input", "1 a 100"},
		"invoice over 100 items":     {f.invoiceImport(token, nil, tooMany...), "invalid_input", "importe no app"},
		"installment out of range":   {f.invoiceImport(token, nil, f.invLine("A", 1, "installment_number", 3, "total_installments", 2)), "invalid_input", "installment_number"},
		"installment total too big":  {f.invoiceImport(token, nil, f.invLine("A", 1, "installment_number", 1, "total_installments", 49)), "invalid_input", "total_installments"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.True(t, tt.res.IsError)
			assert.Equal(t, tt.code, tt.res.Code, tt.res.Message)
			assert.Contains(t, tt.res.Message, tt.msg)
		})
	}
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM mcp_writes`))
}

func TestIntegration_Import_StatementInvoicePaymentStaysOut(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	buy := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "Mercado", "amount": 200, "date": f.today, "category_id": f.catFood.String(), "credit_card_id": f.card.String(),
	}}})
	require.False(t, f.confirm(token, buy).IsError)

	prep := f.statementImport(token, f.stmtLine("PAGAMENTO FATURA CARTAO ROXO", 200), f.stmtLine("Feira", 15))

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, []string{"Fora: pagamento de fatura", "Saída R$ 15,00 · Sem categoria"}, changeAfters(prep))
	assert.Contains(t, fmt.Sprint(prep.Out["warnings"]), "pagamento da fatura do cartão Cartão Roxo")
	require.False(t, f.confirm(token, prep).IsError)
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND type_payment IN ('invoice_payment', 'invoice_advance_payment')`, wUser))
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND description = 'Feira'`, wUser))
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND description LIKE 'PAGAMENTO%'`, wUser))
}

func TestIntegration_Import_InvoiceRules(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.invoiceImport(token, 999.0,
		f.invLine("MERCADO", 50),
		f.invLine("CURSO 2/3", 90, "installment_number", 2, "total_installments", 3),
		f.invLine("PAGAMENTO RECEBIDO", 500, "is_income", true),
	)

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, "Importar fatura no cartão Cartão Roxo: 2 lançamentos novos (saídas R$ 140,00; entradas R$ 0,00), 1 fora.", prep.Out["summary"])
	assert.Equal(t, []string{"Saída R$ 50,00 · Sem categoria", "Saída R$ 90,00 · Sem categoria · parcela 2/3", "Fora: pagamento de fatura"}, changeAfters(prep))
	warnings := fmt.Sprint(prep.Out["warnings"])
	assert.Contains(t, warnings, "pagamento da fatura anterior")
	assert.Contains(t, warnings, "difere do total da fatura informado (R$ 999,00)")
	assert.Contains(t, fmt.Sprint(prep.Out["effects"]), "Limite disponível do cartão Cartão Roxo")

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Len(t, res.Out["entity_ids"], 2)
	assert.Equal(t, int64(3), f.movements(wUser))
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND is_paid`, wUser))
	assert.Equal(t, 4770.0, f.cardLimit())
	assert.Equal(t, 1000.0, f.balance(f.w1))
}

func TestIntegration_Import_InvoiceLinksRegisteredInstallment(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	buy := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "LOJA X", "amount": 300, "date": f.today, "category_id": f.catFood.String(),
		"credit_card_id": f.card.String(), "installments": 3,
	}}})
	require.False(t, f.confirm(token, buy).IsError)

	prep := f.invoiceImport(token, nil, f.invLine("LOJA X 1/3", 100.01, "installment_number", 1, "total_installments", 3))

	require.False(t, prep.IsError, prep.Message)
	assert.Contains(t, prep.Out["summary"], "1 parcelas já registradas com o valor atualizado")
	change := prep.Out["changes"].([]any)[0].(map[string]any)
	assert.Equal(t, "-R$ 100,00 (parcela 1/3 já registrada)", change["before"])
	assert.Equal(t, "-R$ 100,01 (parcela 1/3 já registrada)", change["after"])

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Equal(t, int64(3), f.movements(wUser))
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND amount = -100.01 AND installment_number = 1`, wUser))
	assert.InDelta(t, 4699.99, f.cardLimit(), 0.001)
}

func TestIntegration_Import_FreePlanLimitIsAllOrNothing(t *testing.T) {
	f := newWFix(t)
	t.Setenv("PLAN_FREE_MOVEMENTS_PER_MONTH_LIMIT", "1")
	token := f.connect(wUser, "finance:read", "finance:write")

	res := f.statementImport(token, f.stmtLine("A", 1), f.stmtLine("B", 2))

	assert.True(t, res.IsError)
	assert.Equal(t, "limit_reached", res.Code)
	assert.NotContains(t, res.Raw, "upgrade")
	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 1000.0, f.balance(f.w1))
}

func TestIntegration_Import_ConfirmConflictsWhenALineWasImportedMeanwhile(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	first := f.statementImport(token, f.stmtLine("A", 1), f.stmtLine("B", 2))
	second := f.statementImport(token, f.stmtLine("B", 2))
	require.False(t, f.confirm(token, second).IsError)

	res := f.confirm(token, first)

	assert.Equal(t, "conflict", res.Code)
	assert.Equal(t, int64(1), f.movements(wUser))
}

func TestIntegration_Import_ActivityShowsLines(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	prep := f.statementImport(token, f.stmtLine("UBER TRIP", 23.9))
	require.False(t, f.confirm(token, prep).IsError)

	var tool, changes string
	require.NoError(t, f.db.Raw(`SELECT tool, changes::text FROM mcp_writes WHERE status = 'committed' AND user_id = ?`, wUser).Row().Scan(&tool, &changes))
	assert.Equal(t, "prepare_statement_import", tool)
	assert.Contains(t, changes, "Linha 1")
	assert.Contains(t, changes, "UBER TRIP")
}

func TestIntegration_Import_ConflictWhileAnotherImportRuns(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	line := f.stmtLine("UBER TRIP", 23.9)
	prep := f.statementImport(token, line)
	require.False(t, prep.IsError, prep.Message)

	ctx := context.WithValue(context.Background(), authentication.UserID, wUser) //nolint:staticcheck
	holder := f.db.Begin()
	require.NoError(t, holder.Error)
	defer holder.Rollback()
	require.NoError(t, registry.NewRegistry(f.db).GetImportRepository().
		LockAccount(ctx, holder, domain.ImportKindStatement, f.w1, time.Second))

	blockedConfirm := f.confirm(token, prep)
	blockedPrepare := f.statementImport(token, line)

	for _, res := range []toolRes{blockedConfirm, blockedPrepare} {
		assert.True(t, res.IsError)
		assert.Equal(t, "conflict", res.Code)
		assert.Contains(t, res.Message, "outro import desta conta")
	}
	assert.Zero(t, f.movements(wUser))
	assert.Equal(t, 1000.0, f.balance(f.w1))

	require.NoError(t, holder.Rollback().Error)
	res := f.confirm(token, prep)
	require.False(t, res.IsError, res.Message)
	assert.Equal(t, int64(1), f.movements(wUser))
}

func TestIntegration_Import_InvoiceAboveLimitWarnsAndCommits(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.invoiceImport(token, nil, f.invLine("NOTEBOOK", 5350.2))

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, []any{"O limite disponível do cartão fica em −R$ 350,20 depois deste import"}, prep.Out["warnings"])
	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 5000.0, f.cardLimit())

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Equal(t, int64(1), f.movements(wUser))
	assert.InDelta(t, -350.2, f.cardLimit(), 0.001)

	manual := f.tool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "Mercado", "amount": 10, "date": f.today, "category_id": f.catFood.String(), "credit_card_id": f.card.String(),
	}}})

	assert.True(t, manual.IsError)
	assert.Equal(t, "invalid_input", manual.Code)
	assert.Contains(t, manual.Message, "limite disponível do cartão insuficiente")
}

func TestIntegration_Import_InvoiceRefundInExpenseCategory(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.invoiceImport(token, nil, f.invLine("ESTORNO MERCADO", 40, "is_income", true, "category_id", f.catFood.String()))

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, []string{"Entrada R$ 40,00 · Alimentação"}, changeAfters(prep))

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND amount = 40 AND category_id = ?`, wUser, f.catFood))
	assert.InDelta(t, 5040, f.cardLimit(), 0.001)
}

func TestIntegration_Import_InvoiceRejectsIncomeCategory(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	tests := map[string]struct {
		isIncome bool
	}{
		"should reject an income category when the line is a refund":   {isIncome: true},
		"should reject an income category when the line is a purchase": {isIncome: false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			line := f.invLine("LINHA", 10, "is_income", tc.isIncome, "category_id", f.catSalary.String())

			// Act
			res := f.invoiceImport(token, nil, line)

			// Assert
			assert.True(t, res.IsError)
			assert.Equal(t, "invalid_input", res.Code, res.Message)
			assert.Contains(t, res.Message, "na fatura, category_id deve ser de despesa")
		})
	}
}

func TestIntegration_Import_InvoiceRefundCategoryFromHistory(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	history := `INSERT INTO movements(id, description, amount, date, wallet_id, category_id, user_id, is_paid, type_payment)
		VALUES (gen_random_uuid(), ?, -12, ?, ?, ?, ?, true, 'debit')`
	f.exec(history, "Loja Despesa", f.yesterday, f.w1, f.catFood, wUser)
	f.exec(history, "Loja Receita", f.yesterday, f.w1, f.catSalary, wUser)

	prep := f.invoiceImport(token, nil,
		f.invLine("LOJA DESPESA", 10, "is_income", true),
		f.invLine("LOJA RECEITA", 20, "is_income", true),
		f.invLine("LOJA NOVA", 30, "is_income", true),
	)

	require.False(t, prep.IsError, prep.Message)
	assert.Equal(t, []string{"Entrada R$ 10,00 · Alimentação", "Entrada R$ 20,00 · Sem categoria", "Entrada R$ 30,00 · Sem categoria"}, changeAfters(prep))
}
