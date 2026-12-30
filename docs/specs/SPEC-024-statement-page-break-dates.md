---
id: SPEC-024
type: spec
title: Datas do extrato na virada de página
status: draft
created: 2026-12-30
updated: 2026-12-30
owner: Silvio Ubaldino
parents: [AYD-004@context]
children: []
related: [GLO, SPEC-001]
tags: [statement, import, ai]
superseded_by: null
---

# Spec: Datas do extrato na virada de página (U-127)

## Objetivo
Ler a data certa de cada linha em extratos com a data em cabeçalho de dia (Nubank PDF),
inclusive quando o dia atravessa páginas.

## Critérios de aceite
```gherkin
Cenário: dia partido pela virada de página
  Dado um extrato com a data só no cabeçalho do dia
  Quando o dia continua na página seguinte
  Então todas as linhas dele ficam com a data do cabeçalho

Cenário: soma da seção não bate
  Dado um extrato que declara o total de entradas e saídas por dia
  Quando a soma lida diverge do total
  Então a leitura é repetida uma vez
```

## Contratos consumidos/expostos
Inalterados (AYD-004). O agrupamento por dia é interno ao gateway.

## Casos de borda & fora de escopo
- Borda: a releitura falha ou segue divergente: fica a primeira leitura, com log.
- Fora (depende do AYD-004@context): avisar divergência de extrato na revisão. O mobile hoje
  também não mostra os `warnings` do `extract` na revisão de extrato.

---

## Plano de implementação

### Abordagem técnica
Prompt agrupado por dia e seção, schema de resposta, temperatura 0 e conferência das somas.

### Testes (ver `docs/conventions/testing.md`)
- **Unit:** `gemini_statement_days_test.go`.
- **Manual, com modelo real:** `gemini_statement_eval_test.go` (fixture fictícia em `testdata/`).
  Em 30/12/2026, 57/57 linhas certas em `gemini-3.5-flash` e `gemini-3.5-flash-lite` (API do
  Gemini, não o Vertex de produção).

### Checklist
- [x] Extração agrupada por dia e seção, com totais declarados
- [x] Instrução de virada de página
- [x] Schema de resposta e temperatura 0
- [x] Conferência da soma com uma releitura
- [x] Fixture fictícia no layout Nubank
- [ ] Aviso de divergência na revisão (contrato + mobile)
