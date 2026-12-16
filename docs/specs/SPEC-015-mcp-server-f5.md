---
id: SPEC-015
type: spec
title: MCP server — F5: import de extrato e fatura (parte da api)
status: draft
created: 2026-12-16
updated: 2026-12-16
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [SPEC-001, SPEC-007, SPEC-010, SPEC-012, SPEC-014, GLO]
tags: [mcp, ai, import, statement, invoice]
superseded_by: null
---

# Spec: MCP server — F5 Importar (parte da api)

> **Escopo:** somente a **Fase F5 — Importar** do `AYD-008@context`, sobre a escrita em duas fases
> da F2 (`SPEC-012`) e a abertura da F4 (`SPEC-014`). Web e mobile não mudam.

## Objetivo

A IA do usuário lê o extrato ou a fatura que ele anexou na conversa e importa as linhas pelo MCP,
com as regras do import do app (`SPEC-001`, `SPEC-007`, `SPEC-010`) e o fluxo prévia →
`confirm_write` das outras escritas. A api não recebe arquivo nem chama modelo.

Contratos **não** são redefinidos aqui: vivem no AYD-008 (entradas, saída, regras, `instructions`
literal, descrições travadas pelo golden de `tools/list`).

## Critérios de aceite

```gherkin
Cenário: prévia e confirmação de extrato
  Dado um User com finance:write e uma Wallet
  Quando a IA chama prepare_statement_import com linhas novas
  Então nada é gravado e a prévia traz summary com contagens e totais, uma change por linha e o saldo em effects
  E o confirm_write cria Movements pagos na Wallet, com hash de idempotência, e atualiza o saldo

Cenário: linha já importada
  Dado linhas com o mesmo hash de um import anterior (pelo app ou pelo MCP)
  Quando a IA prepara o import de novo
  Então essas linhas aparecem como "Ignorada: já importada" e o confirm não as grava

Cenário: categoria
  Quando a linha não traz category_id
  Então a categoria vem do histórico do usuário (busca por descrição normalizada), se o sentido bater
  E senão da categoria de fallback do AYD-006 (saída ou entrada)
  E a categoria resolvida é congelada nos args da prévia

Cenário: validação
  Então category_id de sentido diferente de is_income, data futura no extrato, type_payment fora de pix|debit|ted|doc,
    parcela fora de 1..total, total fora de 2..48, mais de 100 linhas (fatura: "importe no app") e categoria de outro usuário
    falham antes de rodar o import, com o índice da linha

Cenário: pagamento de fatura no extrato
  Dado uma Invoice aberta que o import do app casaria com a linha
  Então a linha fica "Fora: pagamento de fatura", com warning do cartão e do vencimento
  E nenhum pagamento ou adiantamento de fatura é gravado

Cenário: fatura
  Quando a IA chama prepare_invoice_import
  Então valem as regras do confirm-invoice: pagamento da fatura anterior, adiantamento e parcela de fatura seguinte ficam fora;
    itens entram pendentes, atualizando a fatura e o limite; parcela n/total cria a série a partir de n
  E invoice_total diferente da soma vira warning

Cenário: parcela já registrada
  Dado uma série de parcelas no cartão
  Quando a linha casa com confiança alta
  Então a parcela é vinculada (só o valor muda, com antes → depois) e a série não é criada de novo
  E com confiança média a linha é criada e o warning traz o installment_group_id para a IA refazer a prévia

Cenário: tudo ou nada
  Então o limite de movimentações do free responde limit_reached sem link, e qualquer outra recusa do import responde invalid_input
  E nada é gravado

Cenário: confirmação depois de mudança
  Dado que uma linha da prévia foi importada por outro caminho antes do confirm
  Então o confirm_write responde conflict

Cenário: catálogo
  Então tools/list com finance:write tem 19 tools, as duas novas com as annotations de prepare_*
  E as instructions são o literal do AYD-008 e o CatalogVersion é 1.3.0
```

## Contratos consumidos/expostos

- **Expostos (MCP):** `prepare_statement_import` e `prepare_invoice_import`, conforme AYD-008
  §"Import de extrato e fatura (F5)". Saída igual à de `prepare_*`; `confirm_write` sem mudança de
  contrato.
- **Consumidos:** `StatementUseCase` (`ApplyImportRules`, `SuggestCategoryFromHistory`,
  `ImportHashes`, `Confirm`, `ConfirmInvoice`). O contrato HTTP de `/v2/statements/*` não muda
  (`StatementConfirmResult.LimitReached` é `json:"-"`).

## Modelo de dados / componentes afetados

Sem migration. `mcp_writes.args` guarda as linhas normalizadas (`importArgs`).

## Casos de borda & fora de escopo

- Linhas idênticas no mesmo envio recebem ordinais, como no app; as duas entram.
- Extrato maior que 100 linhas vai em várias prévias; o hash torna a emenda segura.
- Linha da fatura com `installment_group_id` que não é deste cartão, com o mesmo número e total:
  warning e a série é criada (o usecase não confia no cliente).
- Fora: vínculo com recorrência, pagar fatura pelo import, Gemini no MCP, limite mensal do free no
  `confirm-invoice` (Q15, segue o app).
- A validar: o histórico de categoria do app não casa descrições com acento (a busca no banco tira
  letras acentuadas e a normalização em Go não); vale para o app e para o MCP.

## Plano de implementação

### Abordagem técnica

- **usecase:** o passo do `Extract` depois da leitura vira `ApplyImportRules` (marca pagamentos,
  adiantamentos, competência futura, sugestões de pagamento de fatura e de parcela); a busca por
  histórico do `Classify` vira `SuggestCategoryFromHistory`; `ImportHashes` expõe o cálculo de
  hashes do confirm; o `Confirm` do extrato marca `LimitReached`.
- **mcp:** `write_import.go` normaliza e valida, resolve a categoria, aplica as regras e congela as
  decisões nos args; `runImport` calcula os hashes, verifica vínculos e duplicatas, roda
  `Confirm`/`ConfirmInvoice` na transação da prévia e lê o resultado pelos hashes. Linha esperada
  que não entrou falha a prévia. `rerun` cobre as duas tools.
- **bootstrap:** `writeServices` monta um `StatementUseCase` sobre o registry da transação, sem os
  gateways de IA.

### Passos

1. Refatorar o `StatementUseCase` (sem mudar comportamento do `/extract` e do `/classify`).
2. Tools, normalização, execução e mapeamento de `ErrInvoiceAlreadyPaid`.
3. `instructions`, descrições, golden e `CatalogVersion` 1.3.0.
4. Testes unitários e de integração.

### Arquivos / módulos afetados

`internal/usecase/statement_usecase.go`, `internal/domain/statement.go`,
`internal/mcp/{write_import,write_env,tools_write,instructions,catalog}.go`,
`internal/mcp/testdata/tools_list.golden.json`, `internal/bootstrap/mcp/setup.go`.

### Testes (ver `docs/conventions/testing.md`)

- Unitários: `SuggestCategoryFromHistory`, `ImportHashes`, `LimitReached`; golden e annotations.
- Integração (`MCP_TEST_DATABASE_URL`): prévia e confirm de extrato, repetição, histórico e
  fallback, validações, pagamento de fatura fora, regras de fatura, vínculo de parcela, limite do
  free, conflito e atividade.

### Checklist

- [x] `ApplyImportRules`, `SuggestCategoryFromHistory`, `ImportHashes`, `LimitReached`
- [x] `prepare_statement_import` e `prepare_invoice_import` com `rerun`
- [x] `instructions` do AYD, golden e `CatalogVersion` 1.3.0
- [x] Testes unitários e de integração
- [ ] Deploy (owner)
