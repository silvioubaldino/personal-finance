---
id: SPEC-020
type: spec
title: Dinheiro em centavos inteiros (parte da api)
status: draft
created: 2026-12-29
updated: 2026-12-29
owner: Silvio Ubaldino
parents: [AYD-014@context]
children: []
related: [SPEC-011, SPEC-015, SPEC-016, SPEC-018, GLO]
tags: [money, contract, migration, mcp]
superseded_by: null
---

# Spec: Dinheiro em centavos inteiros (parte da api)

## Objetivo

Fases 1 e 2 do `AYD-014@context`: gravar e calcular dinheiro em centavos inteiros e expor o par
`_cents` em todo campo de dinheiro, sem quebrar clientes atuais. A fase 4 (remover as colunas
antigas) fica fora: não tem volta e depende de aprovação.

## Critérios de aceite

Os cenários da api e do MCP em `AYD-014@context`, mais:

```gherkin
Cenário: api anterior sobre o schema novo
  Dado a migration 032 aplicada
  Então a suíte de aceite da api anterior passa sem alteração

Cenário: coluna antiga normalizada
  Quando a api anterior soma 0.1 em balance
  Então balance e balance_cents ficam iguais, e balance tem no máximo 2 casas

Cenário: nenhum campo de dinheiro sem par
  Então toda rota do contrato devolve o par, e o campo em reais tem no máximo 2 casas
```

## Contratos consumidos/expostos

Os de `AYD-014@context`. O `docs/swagger.yaml` acompanha na fase 2.

## Modelo de dados / componentes afetados

- **Migration 032:** colunas `_cents`, função e triggers `sync_money_cents`, preenchimento.
- **Fase 2:** pacote de dinheiro, `domain`, `model`, repositórios, usecases, handlers, MCP e `Agent`.

## Casos de borda & fora de escopo

- Borda: se a mesma escrita muda `_cents` e a coluna antiga, vale `_cents`.
- Borda: `balance` e `credit_limit` nulos continuam nulos nas duas colunas.
- Fora: assinatura e cupom (`DECIMAL`), `GET /me/export` em centavos, fase 4.

---

## Plano de implementação

### Abordagem técnica

Dois PRs, dois deploys. O primeiro só tem a migration, e a api atual segue funcionando. O segundo
troca o cálculo e o contrato, e pode voltar para o primeiro.

### Antes do deploy da fase 1

Contar em produção as linhas com fração de centavo (Q2 do AYD). O preenchimento muda cada valor em
no máximo meio centavo e **não recalcula saldo**.

```sql
SELECT 'movements' AS origem, count(*) FROM movements WHERE abs(amount * 100 - round(amount * 100)) > 0.0001
UNION ALL SELECT 'recurrent_movements', count(*) FROM recurrent_movements WHERE abs(amount * 100 - round(amount * 100)) > 0.0001
UNION ALL SELECT 'invoices', count(*) FROM invoices WHERE abs(amount * 100 - round(amount * 100)) > 0.0001
UNION ALL SELECT 'estimate_categories', count(*) FROM estimate_categories WHERE abs(amount * 100 - round(amount * 100)) > 0.0001
UNION ALL SELECT 'estimate_sub_categories', count(*) FROM estimate_sub_categories WHERE abs(amount * 100 - round(amount * 100)) > 0.0001
UNION ALL SELECT 'wallets', count(*) FROM wallets WHERE abs(balance * 100 - round(balance * 100)) > 0.0001 OR abs(initial_balance * 100 - round(initial_balance * 100)) > 0.0001
UNION ALL SELECT 'credit_cards', count(*) FROM credit_cards WHERE abs(credit_limit * 100 - round(credit_limit * 100)) > 0.0001;
```

O resíduo de soma (`3367.5800000000004`) não entra na contagem, só fração de verdade. Fazer o deploy
em horário de pouco uso: a api anterior pode falhar em consultas já preparadas.

### Checklist

- [x] Fase 1: migration 032 e teste de integração da trigger
- [x] Fase 1: suíte de aceite da api atual sobre o schema novo
- [ ] Fase 1: contagem em produção
- [x] Fase 2: cálculo e gravação em centavos
- [x] Fase 2: par `_cents` em respostas e requisições
- [x] Fase 2: MCP e `Agent` em reais na borda; hash do import inalterado
- [x] Fase 2: `swagger.yaml`
