---
id: SPEC-021
type: spec
title: Sentido do movimento de cartão no MCP (parte da api)
status: draft
created: 2026-12-29
updated: 2026-12-29
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [AYD-013@context, SPEC-011, SPEC-012, SPEC-015, SPEC-019, GLO]
tags: [mcp, ai, credit-card, invoice, refund]
superseded_by: null
---

# Spec: Sentido do movimento de cartão no MCP (parte da api)

## Objetivo

Em `Movement` de cartão, o sentido vem do sinal do `amount`, na leitura e na edição pelo MCP, e a
edição o preserva. Antes, editar um estorno, mesmo só a descrição, o transformava em débito e mudava
`Invoice` e limite. Origem: U-135.

## Critérios de aceite

```gherkin
Cenário: editar só a descrição de um estorno
  Dado um estorno de R$ 40,00 no cartão, em categoria de despesa
  Quando edito só a descrição e confirmo
  Então amount, total da fatura e limite não mudam

Cenário: editar o valor de um estorno
  Quando mudo o valor de R$ 40,00 para R$ 55,00 e confirmo
  Então o amount fica +55 e fatura e limite sobem R$ 15,00

Cenário: trocar a categoria de um estorno por outra de despesa
  Dado um estorno em categoria de despesa ou em "Sem categoria (receita)"
  Então ele continua crédito, com a mesma fatura e o mesmo limite

Cenário: leitura
  Então list_movements, get_movement e get_invoice devolvem o estorno com is_income true

Cenário: editar uma compra no cartão
  Quando mudo a descrição, o valor ou a categoria (de despesa)
  Então ela continua débito

Cenário: categoria de receita no cartão
  Quando movo uma compra ou um estorno para uma categoria de receita
  Então a prévia é recusada com invalid_input

Cenário: movimento de carteira
  Quando troco a categoria de despesa por uma de receita
  Então o sentido segue a categoria, como antes
```

## Contratos consumidos/expostos

Os de `AYD-008@context` (§2, §4, Q17 e Q18). Formato de entrada e saída das tools inalterado; mudam as
descrições de `amount` e `category_id` em `prepare_movement_update` e uma linha das instructions.

## Modelo de dados / componentes afetados

Sem migração. Só `internal/mcp`.

## Casos de borda & fora de escopo

- Borda: item que já está em categoria de receita continua editável, e reenviar a mesma categoria não
  é recusado.
- Borda: no resumo da edição, o estorno aparece como "crédito no cartão", não "despesa". Prévia de
  estorno feita antes do deploy e confirmada depois dá `conflict`.
- Fora: corrigir estornos que a versão anterior já inverteu.

---

## Plano de implementação

### Abordagem técnica

Uma função decide o sentido de um `Movement` e serve à leitura e à edição. A recusa de categoria de
receita fica no passo comum à prévia e ao `confirm_write`. A "Atividade da IA" grava o resumo e os
valores desse mesmo passo.

### Arquivos / módulos afetados

- `internal/mcp/tools_read.go`, `internal/mcp/write_update.go`, `internal/mcp/instructions.go`
- `internal/mcp/testdata/tools_list.golden.json`

### Testes (ver `docs/conventions/testing.md`)

- **Unitários:** `internal/mcp/movement_direction_test.go`.
- **Aceite, em Postgres real (`MCP_TEST_DATABASE_URL`):**
  `internal/bootstrap/mcp/refund_integration_test.go`, conferindo amount, fatura e limite.

### Checklist

- [x] Teste que reproduz o bug
- [x] Leitura
- [x] Edição, prévia, `confirm_write` e atividade
- [x] Descrições, instructions e golden
- [x] Testes

## A validar

- **Total da fatura em módulo:** `get_invoice`, `list_invoices`, `list_credit_cards` e os efeitos da
  prévia não distinguem fatura a pagar de fatura com crédito. Uma troca de −40 para +40 não aparece
  nos efeitos.
- **Gasto em módulo:** `get_financial_summary`, `get_spending_by_category` e `get_estimates` mostram
  como gasto positivo a categoria ou o período em que os estornos passam das compras.
- **`prepare_movements` no cartão com categoria de receita:** ainda é aceito e cria um crédito, o que
  destoa do `AYD-013` (Decisão 6).
- **Aviso de possível duplicata:** compara o valor em módulo, então uma compra igual a um estorno
  recente do mesmo cartão gera o aviso.
- **`list_movements` com período curto:** só traz itens de cartão de faturas que vencem no período,
  mesmo que a data do item esteja nele.
- **Estornos já invertidos** por edições anteriores pelo MCP: não levantados em produção.
