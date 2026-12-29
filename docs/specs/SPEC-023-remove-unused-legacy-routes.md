---
id: SPEC-023
type: spec
title: Remover as rotas legadas sem uso
status: draft
created: 2026-12-29
updated: 2026-12-29
owner: Silvio Ubaldino
parents: [AYD-005@context]
children: []
related: [SPEC-006, SPEC-022, SPEC-014@web, GLO]
tags: [v2, cleanup]
superseded_by: null
---

# Spec: Remover as rotas legadas sem uso (parte da api)

## Objetivo

Remover as 19 rotas legadas sem nenhuma chamada de 29/11 a 29/12/2026 nos logs de requisição de
produção. Substitui a SPEC-006.

## Pré-requisito

A versão do web da SPEC-014@web precisa estar em produção: a anterior ainda chama 10 dessas rotas em
telas pouco usadas.

## Critérios de aceite

```gherkin
Cenário: rotas retiradas
  Quando um cliente chama uma das 19 rotas removidas
  Então a api responde 404 de rota inexistente

Cenário: rotas ainda em uso
  Quando uma versão antiga do web chama uma das 8 rotas restantes
  Então a api continua atendendo
```

| Removidas | Ficam |
|---|---|
| `PUT`/`DELETE /movements/:id/all-next`, `GET /movements/period` | `POST /movements/simple`, `PUT`/`DELETE /movements/:id`, `POST /movements/:id/pay`, `POST /movements/:id/pay/revert` |
| `POST /wallets`, `GET`/`DELETE /wallets/:id`, `POST /wallets/recalculate/:id` | `GET /wallets`, `PUT /wallets/:id` |
| `POST /categories`, `GET`/`PUT`/`DELETE /categories/:id` | `GET /categories` |
| `POST /subcategories`, `PUT /subcategories/:id` | |
| `GET`/`POST /estimate`, `PUT /estimate/:id`, `POST /sub-estimate`, `PUT /sub-estimate/:id`, `GET /balance/estimate/period` | |

## Casos de borda & fora de escopo

- As 8 restantes saem depois de 30 dias sem chamadas (U-143).
- `GET /v2/balance/estimate/period` fica.
- Nenhuma tabela muda.

---

## Plano de implementação

### Checklist
- [x] Remover rotas, serviços, repositórios e modelos que só elas usavam
- [x] Remover do `swagger.yaml`
- [x] Teste que confere as 19 rotas retiradas e as 8 mantidas
- [ ] Web da SPEC-014@web em produção antes do deploy
