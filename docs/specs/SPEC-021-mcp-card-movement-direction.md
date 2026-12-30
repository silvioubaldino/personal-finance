---
id: SPEC-021
type: spec
title: Sentido do movimento de cartão no MCP (parte da api)
status: draft
created: 2026-12-29
updated: 2026-12-30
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

Analisado na U-136. Os itens 1 a 5 foram reproduzidos em Postgres real por
`internal/bootstrap/mcp/card_pending_integration_test.go`, que registra o comportamento atual: quem
corrigir um item inverte a asserção. As decisões abaixo são recomendação, ainda sem aceite.

| # | Pendência | Resultado | Recomendação | Contrato (`AYD-008`) |
|---|---|---|---|---|
| 1 | `list_movements` com período curto omite item de cartão cuja fatura vence fora dele | Confirmado | Corrigir primeiro | Não muda |
| 2 | Fatura com crédito aparece igual a fatura a pagar; −40 → +40 some dos efeitos | Confirmado | Corrigir | Muda |
| 3 | Estorno líquido aparece como gasto positivo em resumo, categorias e estimates | Confirmado | Corrigir, baixa prioridade | Muda |
| 4 | `prepare_movements` no cartão aceita categoria de receita e cria crédito | Confirmado | Recusar; estorno avulso já entra por `prepare_invoice_import` com `is_income` | A conferir |
| 5 | Compra igual a um estorno recente gera aviso de duplicata | Confirmado | Corrigir comparando o sinal no cartão | Não muda |
| 6 | Estornos já invertidos em produção | Não levantado: sem acesso ao banco | Rodar a consulta abaixo | Não muda |

Sobre o item 1: `get_financial_summary` e `get_spending_by_category` contam o item de cartão no mês de
vencimento da fatura e só quando pago. Isso é o recorte do app e não faz parte da pendência.

Consulta do item 6 (`mcp_writes` guarda um ano de histórico):

```sql
SELECT w.user_id, w.entity_ids[1] AS movement_id, w.committed_at,
       w.before->>'amount' AS before, w.after->>'amount' AS after,
       m.amount_cents / 100.0 AS atual, m.invoice_id
FROM mcp_writes w
LEFT JOIN movements m ON m.id = w.entity_ids[1] AND m.user_id = w.user_id
WHERE w.tool = 'prepare_movement_update' AND w.status = 'committed'
  AND COALESCE(w.before->>'invoice_id', '') <> ''
  AND (w.before->>'amount')::numeric > 0 AND (w.after->>'amount')::numeric < 0
ORDER BY w.committed_at;
```
