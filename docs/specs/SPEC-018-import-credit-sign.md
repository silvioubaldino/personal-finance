---
id: SPEC-018
type: spec
title: Crédito e estorno no import, sentido da linha (parte da api)
status: draft
created: 2026-12-28
updated: 2026-12-28
owner: Silvio Ubaldino
parents: [AYD-013@context]
children: []
related: [SPEC-001, SPEC-007, SPEC-010, SPEC-015, GLO]
tags: [invoice, statement, import, ai]
superseded_by: null
---

# Spec: Crédito e estorno no import, sentido da linha (parte da api)

## Objetivo

O sentido da linha importada passa a ser decidido por regra, a partir do valor como impresso, em
fatura e extrato. Na fatura, a api avisa quando o total impresso indica uma linha com sinal trocado.
Origem: U-132.

## Critérios de aceite

Os cenários da api em `AYD-013@context`, mais:

```gherkin
Cenário: duas linhas candidatas
  Dado que a diferença para o total é o dobro do valor de duas linhas
  Então sai só o total_amount_mismatch

Cenário: linha fora da fatura
  Dado que a única linha candidata está com excluded
  Então não sai possible_sign_error

Cenário: primeira linha apontada
  Então movement_index 0 aparece no JSON, e os outros avisos omitem o campo

Cenário: amount_text é interno
  Então ele não sai na resposta nem no erro de leitura que vai para o log
```

## Contratos consumidos/expostos

Os de `AYD-013@context`: aviso `possible_sign_error` com `movement_index`, `expected` e `detected`
no `POST /v2/statements/extract`. Confirm, classify e MCP inalterados.

## Modelo de dados / componentes afetados

- Sem migração.
- `domain`: `ApplyPrintedSign`, `PossibleSignErrorIndex`, `ExtractWarning.MovementIndex`.
- `infrastructure/gateway`: `amount_text` nos três prompts e na leitura da resposta.
- `usecase`: aviso ao fim de `ApplyImportRules`, depois de marcadas as parcelas futuras.

## Casos de borda & fora de escopo

- Borda: o total da fatura é tratado como dívida, porque o modelo erra o sinal dele. Fatura que fecha
  com saldo credor pode não receber o aviso, ou recebê-lo na linha errada.
- Borda: a comparação é exata em centavos; `C`/`D` sem sinal não vira regra (vale o `amount`).
- Borda: `amount_text` ausente ou em outro formato não derruba a extração.
- Fora: Q1 e Q2 do AYD, clientes web e mobile.

---

## Diagnóstico (fase 1 do AYD)

PDFs sintéticos com dados fictícios, enviados ao Gemini com os prompts da `develop` (antes) e desta
entrega (depois). 10 rodadas por linha da tabela, modelo `gemini-3.5-flash-lite`, em 28/12/2026.

| Documento | Prompt | Rodadas com sinal trocado, antes | Depois |
|---|---|---|---|
| Fatura Inter, 1 compra e 1 crédito `+ R$` | fatura | 0 de 10 | 0 de 10 |
| Fatura Inter, 1 compra e 1 crédito `+ R$` | detecção | 0 de 10 | 0 de 10 |
| Fatura Inter, 10 linhas (parcela, pagamento, 2 créditos) | fatura | 0 de 10 | 0 de 10 |
| Fatura Inter, 10 linhas (parcela, pagamento, 2 créditos) | detecção | 0 de 10 | 0 de 10 |
| Extrato, 10 linhas com `+` e `-` | extrato | 0 de 10 | 0 de 10 |
| Extrato, 10 linhas com `+` e `-` | detecção | 0 de 10 | 0 de 10 |

- **Causa:** a troca de sinal (H1) **não foi reproduzida**. Isso não a descarta, nem confirma H2: só o
  `amount` do registro real distingue as duas.
- **Qualidade geral:** igual antes e depois em número de linhas, data, valor, descrição, parcela, tipo
  do documento e total da fatura (440 linhas em cada fase, sem erro).
- **`amount_text`:** sinal copiado corretamente nas 440 linhas.
- **Regressão achada e corrigida:** na primeira versão do prompt, a detecção devolveu o total da
  fatura como texto (`"R$ 44,10"`) em 4 de 9 leituras de fatura, o que derruba a extração. O prompt
  agora diz que os demais valores são números; não se repetiu nas 20 leituras seguintes.
- **`gemini-3.5-flash`:** 15 leituras válidas da fatura curta com o prompt antigo, 0 trocas. A cota
  diária gratuita acabou antes do "depois".

**Limites:** as rodadas chamaram o modelo direto pela Gemini API, sem passar pelo endpoint
`/extract` nem pelo Vertex AI usado em produção. O modelo de produção (`VERTEX_MODEL`) não está no
repositório. Os PDFs são limpos e com texto selecionável.

## Plano de implementação

### Abordagem técnica

O modelo copia o valor impresso em `amount_text` e a api decide: `+` junto ao valor é crédito sempre;
`-` junto ao valor é débito só no extrato; no resto vale o `amount` do modelo. O aviso usa a mesma
soma do `total_amount_mismatch`.

### Passos

1. Diagnóstico com PDFs sintéticos.
2. `amount_text` e regra do sinal.
3. `possible_sign_error` e swagger.
4. Repetir as rodadas e comparar.

### Arquivos / módulos afetados

- `internal/domain/statement.go`
- `internal/infrastructure/gateway/gemini_vision_gateway.go`
- `internal/usecase/statement_usecase.go`
- `docs/swagger.yaml`

### Testes (ver `docs/conventions/testing.md`)

- **Linha com + no Inter, extrato com sinal explícito, "-" que não é do valor:**
  `gemini_vision_parse_test.go`, `statement_sign_test.go`.
- **Abate a fatura e devolve limite:** `invoice_import.feature`, "A refund reduces the invoice and
  gives the limit back" (já existia).
- **Total denuncia sinal trocado e bordas do aviso:** `statement_sign_error_test.go`,
  `statement_sign_test.go`.

### Checklist

- [x] Diagnóstico com PDFs sintéticos
- [x] `amount_text` e regra do sinal em fatura, extrato e detecção
- [x] `possible_sign_error` e swagger
- [x] Testes
- [ ] Web e mobile (SPECs próprias)

## A validar

- Ler o `amount` do registro real da U-132: negativo indica H1, positivo indica H2.
- Repetir as rodadas com o modelo e o Vertex AI de produção.
- Valor monetário devolvido como texto com `R$` ou milhar (`"R$ 1.250,00"`) derruba a extração
  inteira (comportamento já existente em `flexibleFloat64`).
- Nota de release: linhas já gravadas com sinal errado se corrigem editando o lançamento; reimportar
  cria a linha certa ao lado da errada (risco previsto no AYD).
