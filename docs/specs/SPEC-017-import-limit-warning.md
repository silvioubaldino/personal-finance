---
id: SPEC-017
type: spec
title: Limite do cartão e saldo da carteira não barram o import (parte da api)
status: draft
created: 2026-12-28
updated: 2026-12-28
owner: Silvio Ubaldino
parents: [AYD-011@context]
children: []
related: [SPEC-001, SPEC-010, SPEC-015, SPEC-016, GLO]
tags: [invoice, statement, credit-card, wallet, import, limit]
superseded_by: null
---

# Spec: Limite do cartão e saldo da carteira não barram o import (parte da api)

## Objetivo

O import de fatura e o pagamento de fatura vindo do extrato registram o que já aconteceu: não são
recusados por limite nem por saldo. O confirm de fatura avisa quando o limite disponível fica
negativo. Ações novas do usuário (compra manual e botão de pagar ou adiantar) continuam barradas.

## Critérios de aceite

Os cenários de `AYD-011@context`, mais:

```gherkin
Cenário: reenvio da fatura
  Quando reenvio uma fatura já importada
  Então nada é criado e não há aviso

Cenário: vínculo que estoura o limite
  Quando vinculo uma parcela com valor maior que o registrado e o limite fica negativo
  Então o valor é atualizado e há aviso

Cenário: adiantamento no extrato sem saldo
  Quando importo o extrato com um adiantamento maior que o saldo
  Então o adiantamento é registrado e a carteira fica negativa

Cenário: editar cartão com limite negativo
  Quando atualizo o cartão mantendo o limite negativo atual
  Então a alteração é aceita; outro valor negativo é recusado, e a criação continua recusando
```

## Contratos consumidos/expostos

Os de `AYD-011@context`: `warnings[]` (`credit_limit_exceeded`) no `confirm-invoice`, sem o `403`
de limite; aviso no `prepare_invoice_import`. Requests inalterados.

## Modelo de dados / componentes afetados

- Sem migração. `credit_cards.credit_limit` passa a ficar negativo pelo import.
- `domain`: crédito nunca é barrado por limite; `StatementConfirmResult.Warnings`.
- `usecase`: confirm de fatura, pagamento e adiantamento (`AllowNegativeBalance`, só no extrato),
  atualização do cartão.
- `infrastructure/repository`: `AddCreditLimit` devolve o limite novo (`RETURNING`, mesma ida).
- `mcp`: aviso na prévia do import de fatura.

## Casos de borda & fora de escopo

- Borda: o aviso exige consumo líquido de limite no import e limite negativo depois, em centavos.
- Fora: clientes web e mobile, crédito e estorno no import (AYD-013), separar limite total de
  disponível.

---

## Plano de implementação

### Abordagem técnica

O import deixa de consultar o limite; o delta continua acumulado e gravado de uma vez. O valor do
aviso vem do `UPDATE`, não do cartão lido antes. O extrato passa `AllowNegativeBalance` ao usecase
de fatura; os handlers HTTP não expõem o campo.

### Passos

1. Regra de crédito no domínio e remoção de `ErrInsufficientCreditLimit`.
2. Aviso no confirm de fatura e no MCP.
3. Pagamento de fatura do extrato sem exigir saldo.
4. Atualização de cartão com limite negativo.
5. Testes e swagger.

### Arquivos / módulos afetados

- `internal/domain/{creditcard,statement}.go`
- `internal/usecase/{statement_confirm,statement_confirm_invoice,statement_confirm_statement}.go`,
  `invoice_usecase.go`, `invoice_advance_usecase.go`, `creditcard_usecase.go`
- `internal/infrastructure/{api/errors_handler.go,repository/import_repository.go}`
- `internal/mcp/{write_env,write_import}.go`, `docs/swagger.yaml`

### Testes (ver `docs/conventions/testing.md`)

- **Aceite:** `test/acceptance/features/import/invoice/invoice_import_credit_limit.feature`; o
  cenário da IA fica em `internal/bootstrap/mcp/import_integration_test.go`.
- **Unit:** `statement_credit_limit_test.go`, `invoice_negative_balance_test.go`,
  `creditcard_usecase_test.go`.

### Checklist

- [x] Crédito não é barrado por limite; compra manual continua barrada
- [x] Import de fatura sem recusa por limite e `warnings` na resposta
- [x] Aviso no MCP
- [x] Extrato paga e adianta fatura sem saldo; botão continua barrando
- [x] Atualização de cartão com limite negativo
- [x] Testes e swagger
- [ ] Web e mobile (SPECs próprias)

## A validar

- A atualização do cartão grava o limite enviado de forma absoluta: um cliente com o valor antigo
  pode sobrescrever o consumo de um import simultâneo (comportamento já existente).
