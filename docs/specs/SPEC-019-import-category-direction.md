---
id: SPEC-019
type: spec
title: Categoria coerente com o sentido no import (parte da api)
status: draft
created: 2026-12-28
updated: 2026-12-28
owner: Silvio Ubaldino
parents: [AYD-013@context]
children: []
related: [SPEC-001, SPEC-007, SPEC-009, SPEC-015, SPEC-018, GLO]
tags: [invoice, statement, import, category, ai, mcp]
superseded_by: null
---

# Spec: Categoria coerente com o sentido no import (parte da api)

## Objetivo

Fase 4 do `AYD-013@context` (Decisões 6 e 7). Na fatura, toda linha fica em categoria de despesa,
inclusive estorno. No extrato, uma sugestão de categoria que contraria o sentido da linha é
descartada. Origem: U-132.

## Critérios de aceite

```gherkin
Cenário: estorno sem categoria na fatura
  Dado uma linha de fatura com amount positivo e sem category_id, única ou parcelada
  Quando confirmo o import
  Então ela é gravada em "Sem categoria" (despesa), com o amount positivo

Cenário: categoria enviada na fatura
  Dado uma linha de fatura com category_id
  Quando confirmo o import
  Então ela é gravada nessa categoria, sem validação de sentido

Cenário: sugestão para estorno na fatura
  Dado um estorno cuja descrição tem histórico em categoria de despesa
  Quando o classify roda com source_type "invoice"
  Então a categoria do histórico é sugerida

Cenário: categoria de receita na fatura
  Dado um histórico ou uma sugestão da IA em categoria de receita
  Quando o classify roda com source_type "invoice"
  Então essa categoria não é sugerida

Cenário: histórico que contraria o sentido no extrato
  Dado uma entrada cuja descrição tem histórico em categoria de despesa
  Quando o classify roda com source_type "statement"
  Então a categoria do histórico não é sugerida e a linha segue para a IA

Cenário: sugestão incompatível da IA
  Dado source_type informado e uma sugestão da IA de sentido errado ou de categoria inexistente
  Então a linha volta sem categoria, na mesma posição

Cenário: cliente antigo
  Quando o classify roda sem source_type
  Então nenhuma sugestão é filtrada

Cenário: source_type desconhecido
  Então o classify responde 400

Cenário: estorno na fatura pelo MCP
  Quando a IA manda uma linha com is_income true e uma categoria de despesa em prepare_invoice_import
  Então a prévia é aceita e mostra a linha como entrada
  E uma categoria de receita é recusada com invalid_input

Cenário: estorno sem categoria pelo MCP
  Dado uma linha com is_income true e sem category_id em prepare_invoice_import
  Então vale o histórico, se for de despesa, e senão "Sem categoria" (despesa)
```

## Contratos consumidos/expostos

Os de `AYD-013@context`: `source_type` opcional no `POST /v2/statements/classify`. Payloads do
confirm, do confirm-invoice e das tools do MCP inalterados.

## Modelo de dados / componentes afetados

- Sem migração.
- `domain`: `StatementClassifyInput.SourceType`.
- `usecase`: filtro no `Classify` e fallback do `ConfirmInvoice`.
- `infrastructure/gateway`: `is_income` nas categorias enviadas à IA.
- `mcp`: categoria das linhas de `prepare_invoice_import`.

## Casos de borda & fora de escopo

- Borda: na fatura, a IA recebe só as categorias de despesa, para não gastar a sugestão numa categoria
  que seria descartada.
- Borda: `amount` zero conta como saída, como no fallback do `AYD-006`.
- Borda: o histórico olha só a categoria mais usada da descrição. Se ela for incompatível, a linha vai
  para a IA, mesmo que a segunda mais usada servisse.
- Borda: se a IA falhar, as linhas sem histórico voltam sem categoria, como hoje.
- Fora: recategorizar lançamentos já gravados; clientes web e mobile (fase 5).

---

## Plano de implementação

### Abordagem técnica

A regra de sentido fica no `Classify`, sobre as categorias já carregadas, e vale para histórico e IA.
O fallback da fatura deixa de olhar o sinal; o do extrato não muda. No MCP, a mesma regra vale só para
`prepare_invoice_import`. O sinal do `amount`, o total da fatura e o limite não mudam.

### Passos

1. `source_type` e filtro no classify; `is_income` para a IA.
2. Fallback do confirm-invoice, linha única e parcelada.
3. `prepare_invoice_import`.
4. Swagger, testes e suíte de aceite.

### Arquivos / módulos afetados

- `internal/domain/statement.go`
- `internal/usecase/statement_usecase.go`, `internal/usecase/statement_confirm_invoice.go`
- `internal/infrastructure/gateway/gemini_classification_gateway.go`
- `internal/mcp/write_import.go`
- `docs/swagger.yaml`

### Testes (ver `docs/conventions/testing.md`)

- **Classify:** `statement_classify_source_type_test.go`, `invoice_import.feature`,
  `statement_import.feature`.
- **Fallback da fatura:** `invoice_import.feature` ("A refund is not classified as income" sai de
  `@wip`), `statement_confirm_invoice_category_test.go`.
- **400 e prompt da IA:** `statement_api_test.go`, `gemini_classification_gateway_test.go`.
- **MCP:** `internal/bootstrap/mcp/import_integration_test.go`.

### Checklist

- [x] `source_type` no classify
- [x] Fallback da fatura
- [x] `prepare_invoice_import`
- [x] Swagger
- [x] Testes
- [ ] Web e mobile (SPECs próprias)

## A validar

- **Leitura pelo MCP:** `list_movements` e `get_movement` devolvem o valor em módulo com o `is_income`
  da categoria. Um estorno em categoria de despesa aparece como saída. O AYD cita o comportamento, mas
  não define a correção. A prévia do import não tem o problema: usa o sentido da linha.
- **Edição pelo MCP:** `prepare_movement_update` recalcula o sinal pela categoria. Editar um estorno em
  categoria de despesa, mesmo só a descrição, troca o crédito por débito.
- Estornos já gravados em "Sem categoria (receita)" ficam como estão (fora de escopo no AYD).
- Qualidade das sugestões do modelo de produção com `is_income` no prompt: não medida.
