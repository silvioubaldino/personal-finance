---
id: SPEC-016
type: spec
title: Confirm do import atômico, idempotente e em lote (parte da api)
status: draft
created: 2026-12-28
updated: 2026-12-28
owner: Silvio Ubaldino
parents: [AYD-009@context, AYD-010@context]
children: []
related: [SPEC-001, SPEC-009, SPEC-010, SPEC-015, GLO]
tags: [invoice, statement, import, idempotency, concurrency, performance]
superseded_by: null
---

# Spec: Confirm do import atômico, idempotente e em lote (parte da api)

> **Escopo:** fase 1 do `AYD-009@context` (decisões 1 a 6 e 8) e o `AYD-010@context`, menos a
> verificação de região do banco.

## Objetivo

`POST /v2/statements/confirm-invoice`, `POST /v2/statements/confirm` e o import do MCP gravam o
request inteiro numa única transação, serializada por conta, com número constante de idas ao banco.
Reenviar o mesmo payload é sempre seguro.

## Critérios de aceite

```gherkin
Cenário: confirms simultâneos do mesmo arquivo
  Quando vários confirms iguais chegam ao mesmo tempo, mesmo com o pool de conexões no mínimo
  Então um cria tudo, os demais devolvem already_imported
  E totais, limite e saldo mudam uma única vez

Cenário: falha inesperada na gravação
  Quando qualquer gravação falha
  Então nada é persistido e a resposta é de erro, sem a falha aparecer em errors

Cenário: recusa previsível de linha
  Quando uma linha tem data inválida ou uma parcela cai numa fatura futura já paga
  Então ela sai em errors e skipped e o restante é importado

Cenário: fatura alvo já paga
  Então o request é recusado com 422 e nada é gravado, nem fatura nova

Cenário: outro import da mesma conta em andamento
  Quando o lock da conta não é obtido no prazo
  Então a resposta é 409 import_in_progress e nada é gravado
  E no MCP o erro é conflict, na prévia e no confirm_write

Cenário: linha já importada no extrato
  Quando ela é reenviada com recurrence_id ou invoice_payment
  Então é pulada e nada é criado ou alterado

Cenário: duas compras parceladas idênticas no mesmo documento
  Então as duas séries são criadas completas

Cenário: número de consultas constante
  Quando confirmo um import de 10 linhas e outro de 100, de fatura ou de extrato
  Então os dois usam no máximo 20 idas ao banco, fora linhas de pagamento e blocos de insert

Cenário: total, limite e saldo sob concorrência
  Quando lançamentos, edições, exclusões e pagamentos acontecem em paralelo
  Então total da fatura, limite e saldo mudam só por delta e nenhuma soma se perde
```

## Contratos consumidos/expostos

Os de `AYD-009@context` (resposta com `already_imported`, `409 import_in_progress`, garantia de
reenvio) e o alvo de idas e observabilidade de `AYD-010@context`. Requests inalterados.

## Modelo de dados / componentes afetados

- Sem migração. Sem índice único (fase 3).
- `usecase`: confirm de fatura e de extrato, deltas de total, limite e saldo.
- `infrastructure/repository`: `ImportRepository` (lock, leituras e gravações em lote).
- `mcp`: lock antes da prévia e do `confirm_write`; KPIs só depois do commit.
- `pkg/metrics`: `import_confirm_duration_seconds`, `import_confirm_lines`,
  `import_lock_wait_seconds` (rótulo `kind`).

## Casos de borda & fora de escopo

- Borda: duas linhas vinculadas à mesma recorrência e mês (a segunda enxerga a primeira); linhas de
  pagamento de fatura seguem uma a uma, em savepoint, enxergando as linhas anteriores; o teto do
  plano `free` para o processamento na primeira linha acima dele.
- Fora: relatório e limpeza de duplicatas (fase 2), índice único (fase 3), limite do cartão
  (AYD-011), crédito e estorno (AYD-013), região do banco.

---

## Plano de implementação

### Abordagem técnica

Carregar, decidir em memória, gravar em lote, tudo com a mesma `tx`. As consultas do
`ImportRepository` usam `pgx.QueryExecModeExec`, sem prepare, para custar uma ida cada uma. O lock é um
`pg_advisory_xact_lock` sobre (`user_id`, tipo, conta), com `lock_timeout` restaurado logo após a
aquisição. Ordem global de locks: conta, faturas (por ID), movimentos, cartão, carteiras (por ID).
Pagamentos de fatura reaproveitam o usecase de fatura construído sobre a `tx`.

### Passos

1. Total, limite e saldo por delta em todos os caminhos.
2. `ImportRepository` e novo fluxo dos dois confirms.
3. Lock, `409`, `already_imported`, ordinal no hash das parcelas.
4. MCP, métricas, testes e swagger.

### Arquivos / módulos afetados

- `internal/usecase/balance_deltas.go`, `statement_confirm.go`, `statement_confirm_invoice.go`,
  `statement_confirm_statement.go`, `statement_invoice_book.go`
- `internal/infrastructure/repository/import_repository.go`
- `internal/bootstrap/{statement,mcp,registry}`, `internal/mcp`, `pkg/metrics`

### Testes (ver `docs/conventions/testing.md`)

- **Aceite:** `test/acceptance`.
- **Unit:** `statement_*_test.go` em `internal/usecase`.
- **Integração:** `balance_concurrency_integration_test.go` e
  `statement_confirm_integration_test.go` (`BALANCE_TEST_DATABASE_URL`);
  `internal/bootstrap/mcp` (`MCP_TEST_DATABASE_URL`).

### Checklist

- [x] Deltas de total, limite e saldo (decisão 5)
- [x] Transação única e carga/decisão/gravação em lote
- [x] Lock por conta, espera de 10 s e `409`
- [x] Fatura e parcelas travadas e revalidadas
- [x] Ordinal no hash das séries
- [x] `already_imported`, swagger, MCP e métricas
- [x] Testes de concorrência, pool mínimo e contagem de idas
- [ ] Fase 2: relatório e limpeza das duplicatas
- [ ] Fase 3: índice único parcial
- [ ] Verificação da região do banco e do Cloud Run

## Idas ao banco medidas

Postgres real, pool novo com a configuração de produção, nenhum prepare. O total inclui
`BEGIN`, `COMMIT` e o ping que o `database/sql` faz numa conexão ociosa.

| Import | Comandos | Idas |
|---|---|---|
| Fatura, 10 ou 100 linhas, com séries 12x e vínculos | 15 | 16 |
| Fatura nova, 60 linhas | 11 | 12 |
| Pior caso, 10 linhas: faturas novas, séries e vínculos | 16 | 17 |
| Pior caso, 100 linhas (720 movimentos, 2 blocos de insert) | 17 | 18 |
| Extrato, 10 ou 100 linhas, com recorrências | 12 | 13 |

## A validar

- Mudanças visíveis: falha inesperada (inclusive categoria inexistente) derruba o request inteiro;
  carteira inexistente no extrato responde `404`; parcelas já gravadas são detectadas por hash uma a
  uma; fatura que não receberia item não é mais criada.
- O alvo de p95 só pode ser confirmado em produção.
- Lançamento manual simultâneo ainda pode criar duas faturas do mesmo período (AYD-009, Q2).
- Se uma fatura sumir entre a leitura e o lock, o confirm responde `409 import_in_progress`.
