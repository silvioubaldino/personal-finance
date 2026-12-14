package mcp

import (
	"context"
	"errors"
	"time"

	"personal-finance/internal/mcp/oauth"
	"personal-finance/pkg/log"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// CatalogVersion muda quando tools/list muda (golden em testdata/tools_list.golden.json).
const CatalogVersion = "1.0.0"

// toolScope guarda o escopo exigido por tool, para filtrar tools/list e barrar chamadas.
type toolScope map[string]string

var readOnly = &sdk.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: ptr(false)}

func ptr[T any](v T) *T { return &v }

// addRead registra uma tool de leitura (finance:read) com rate limit e log estruturado.
func addRead[In, Out any](s *sdk.Server, scopes toolScope, guard *callGuard, name, title, desc string, h sdk.ToolHandlerFor[In, Out]) {
	scopes[name] = oauth.ScopeRead
	ann := *readOnly
	ann.Title = title
	sdk.AddTool(s, &sdk.Tool{Name: name, Title: title, Description: desc, Annotations: &ann},
		func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
			var zero Out
			pr := principalFrom(ctx)
			if pr == nil {
				return nil, zero, errors.New("não autenticado")
			}
			if !pr.HasScope(oauth.ScopeRead) {
				return nil, zero, &ToolError{Code: "insufficient_scope", Message: "esta conexão não tem permissão de leitura"}
			}
			if !guard.allow(pr, time.Now()) {
				return nil, zero, &ToolError{Code: "rate_limited", Message: "muitas chamadas; aguarde um minuto"}
			}
			start := time.Now()
			res, out, err := h(ctx, req, in)
			outcome := "ok"
			if err != nil {
				outcome = "error"
			}
			// Leituras vão para log estruturado, sem argumentos (AYD-008, "Modelo de domínio").
			log.InfoContext(ctx, "mcp tool call",
				log.String("tool", name), log.String("connection_id", pr.ConnectionID.String()),
				log.String("outcome", outcome), log.Int64("duration_ms", time.Since(start).Milliseconds()))
			return res, out, err
		})
}

// registerReadTools monta as tools de leitura do AYD-008 §3.
func registerReadTools(s *sdk.Server, scopes toolScope, guard *callGuard, d Deps) {
	addRead(s, scopes, guard, "get_context", "Contexto do usuário",
		"Chame primeiro. Hoje (fuso America/Sao_Paulo), moeda, plano (free/plus), Limits e uso, carteira padrão.", d.getContext)
	addRead(s, scopes, guard, "list_wallets", "Listar carteiras",
		"Carteiras (Wallet) do usuário com ID e saldo (Balance, só pago).", d.listWallets)
	addRead(s, scopes, guard, "list_categories", "Listar categorias",
		"Categorias e subcategorias com ID. is_income=true é entrada.", d.listCategories)
	addRead(s, scopes, guard, "list_credit_cards", "Listar cartões de crédito",
		"Cartões de crédito com limite, fechamento, vencimento e a fatura aberta.", d.listCreditCards)
	addRead(s, scopes, guard, "list_movements", "Listar movimentações",
		"Movimentações (Movement) do período com filtros, paginadas. Não some os itens para obter totais: use get_financial_summary.", d.listMovements)
	addRead(s, scopes, guard, "get_movement", "Ver movimentação",
		"Uma movimentação por ID, com updated_at.", d.getMovement)
	addRead(s, scopes, guard, "list_invoices", "Listar faturas",
		"Faturas (Invoice) do período, com adiantamentos e restante a pagar.", d.listInvoices)
	addRead(s, scopes, guard, "get_invoice", "Ver fatura",
		"Uma fatura por ID, com adiantamentos, restante e itens.", d.getInvoice)
	addRead(s, scopes, guard, "get_financial_summary", "Resumo financeiro",
		"Entradas, saídas e resultado do período no recorte de \"realizado\" do app (os mesmos números), total e por mês.", d.getFinancialSummary)
	addRead(s, scopes, guard, "get_spending_by_category", "Gastos por categoria",
		"Saídas realizadas do período por categoria, no recorte do app.", d.getSpendingByCategory)
	addRead(s, scopes, guard, "get_estimates", "Planejamento do mês",
		"Orçado × realizado (Estimate) do mês, por categoria e subcategoria.", d.getEstimates)
	addRead(s, scopes, guard, "list_recurrent_movements", "Listar recorrências",
		"Movimentações recorrentes (RecurrentMovement) ativas.", d.listRecurrents)
}
