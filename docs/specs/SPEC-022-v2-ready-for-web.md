---
id: SPEC-022
type: spec
title: v2 pronta para receber o web (parte da api)
status: draft
created: 2026-12-29
updated: 2026-12-29
owner: Silvio Ubaldino
parents: [AYD-005@context, AYD-007@context]
children: []
related: [PDR-002@context, SPEC-008, SPEC-014@web, GLO]
tags: [v2, wallet, recurrence, estimate]
superseded_by: null
---

# Spec: v2 pronta para receber o web (parte da api)

## Objetivo

O web é o último cliente nas rotas legadas (U-139). Esta spec fecha o que faltava na v2 para ele
migrar sem perder comportamento, e tira o bloqueio por saldo insuficiente (PDR-002@context).

## Critérios de aceite

```gherkin
Cenário: saldo insuficiente não bloqueia
  Dado uma Wallet com Balance de R$ 1.000,00
  Quando pago um Movement, uma InternalTransfer ou uma Invoice acima desse valor
  Então a operação é aceita e o Balance fica negativo

Cenário: editar ou excluir uma ocorrência não duplica as seguintes
  Dado uma RecurrentMovement com a ocorrência de maio já paga ou editada
  Quando edito ou excluo só a ocorrência de março
  Então maio continua com uma única ocorrência, com os seus dados

Cenário: Estimate duplicado
  Dado um Estimate da Category (ou Subcategory) em março
  Quando crio outro para a mesma Category (ou Subcategory) em março
  Então a api responde 409 e nada muda

Cenário: subcategorias acima da categoria
  Dado um Estimate de R$ 500,00 na Category
  Quando a soma das Subcategories passa a R$ 650,00
  Então o Estimate da Category sobe para R$ 650,00

Cenário: PUT de Movement sem data
  Quando edito um Movement sem enviar date
  Então a api responde 400
```

## Contratos consumidos/expostos

Rotas da v2 sem mudança de formato. Deixa de existir o 422 "Insufficient wallet balance". O PUT de
`Movement` passa a devolver o `id`. O limite do `CreditCard` continua recusando compra nova.

## Casos de borda & fora de escopo

- Reduzir o Estimate da Category para menos que a soma das Subcategories continua aceito na v2
  (o legado recusava com 500).
- `POST /v2/sub-estimate/` exige `estimate_category_id`, e a Subcategory precisa ser da mesma Category.
- O MCP mostra em `effects` quando o Estimate da Category sobe junto.
- `DELETE /wallets/:id` legado passa a filtrar por `user_id`; a rota sai na SPEC-023.

---

## Plano de implementação

### Checklist
- [x] Remover a checagem de saldo dos usecases, os erros associados e o mapeamento para 422
- [x] Mover as ocorrências gravadas para a nova cadeia ao editar ou excluir uma ocorrência
- [x] 409 para Estimate duplicado e ajuste do Estimate da Category, na mesma transação
- [x] 400 para PUT de Movement sem data
- [x] Cenários de aceite e testes unitários
