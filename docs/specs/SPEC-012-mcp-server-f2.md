---
id: SPEC-012
type: spec
title: MCP server — F2: escrita com confirmação (parte da api)
status: draft
created: 2026-12-14
updated: 2026-12-14
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [SPEC-011, SPEC-005@web, SPEC-006@mobile, GLO]
tags: [mcp, ai, security, write]
superseded_by: null
---

# Spec: MCP server — F2 Escrita (parte da api)

> **Escopo:** somente a **Fase F2 — Escrita** do `AYD-008@context`, sobre a F1 (`SPEC-011`).
> Endurecimento é F3; abertura geral é F4. Nada aqui vai a produção antes da F4: segue atrás de
> `users.mcp_enabled`.

## Objetivo

Acrescentar ao servidor MCP as tools de **escrita em duas etapas**: `prepare_*` roda o usecase real
numa transação que sempre sofre rollback (nada é gravado), devolve `summary`, `changes`, `effects` e
`warnings` e guarda uma `WriteConfirmation` pendente; `confirm_write` só grava depois do "sim" do
usuário, reexecutando o mesmo usecase na transação que comita. Mais o endpoint de atividade da
conexão (consumido pela tela "Atividade da IA" do web/mobile) e a limpeza das escritas vencidas.

Contratos **não** são redefinidos aqui: vivem no AYD-008 (inclusive o `instructions`/system prompt,
literal do AYD, e os schemas das tools, travados pelo golden file).

## Critérios de aceite

```gherkin
Cenário: prepare não grava nada
  Dado uma McpConnection com finance:write
  Quando o cliente chama prepare_movements com uma despesa válida
  Então a resposta traz confirmation_id, expires_at (10 minutos), summary, changes, effects e warnings
  E nenhum Movement, saldo, fatura ou limite foi alterado
  E existe uma WriteConfirmation pendente da conexão

Cenário: confirm grava uma única vez
  Dado uma prévia pendente
  Quando o cliente chama confirm_write com confirmation_id e o summary idêntico
  Então os Movements são gravados, a WriteConfirmation fica committed e a resposta traz entity_ids e app_url

Cenário: confirmar de novo é idempotente
  Dado uma prévia já confirmada
  Quando o cliente chama confirm_write com o mesmo confirmation_id e summary
  Então recebe o mesmo resultado e nada é gravado de novo

Cenário: confirmação de outra conexão ou usuário
  Dado uma prévia da conexão A
  Quando outra conexão, do mesmo ou de outro User, chama confirm_write com o id dela
  Então a tool responde isError com error.code confirmation_not_found

Cenário: id desconhecido
  Quando o cliente chama confirm_write com um id inexistente
  Então a tool responde confirmation_not_found

Cenário: prévia vencida
  Dado uma prévia com mais de 10 minutos
  Quando o cliente chama confirm_write
  Então a tool responde confirmation_not_found e nada é gravado

Cenário: summary diferente
  Dado uma prévia pendente
  Quando o cliente chama confirm_write com um summary que difere do da prévia
  Então a tool responde summary_mismatch e nada é gravado

Cenário: dado mudou entre prévia e confirmação
  Dado uma prévia de edição de um Movement
  E o User editou esse Movement no app depois da prévia
  Quando o cliente chama confirm_write
  Então a tool responde conflict e nada é gravado

Cenário: lote é atômico
  Dado um prepare_movements com vários itens e um deles inválido
  Quando o cliente o chama
  Então a tool responde invalid_input indicando o item (movements[i]) e nada é pendente
  E num confirm cujo re-run falhe em um item, nenhum item é gravado

Cenário: despesa e receita pela categoria
  Quando o cliente prepara um amount positivo numa categoria com is_income false (ou true)
  Então o Movement é gravado como despesa (ou receita) com o sinal do domínio

Cenário: carteira padrão
  Dado um User com uma única Wallet
  Quando o cliente prepara uma despesa sem wallet_id nem credit_card_id
  Então a Wallet única é usada e um warning informa qual
  E com mais de uma Wallet a tool responde invalid_input

Cenário: data passada nasce paga, futura pendente
  Quando o cliente prepara uma despesa na carteira sem informar is_paid
  Então data até hoje (America/Sao_Paulo) nasce paga e data futura nasce pendente
  E compra no cartão nasce sempre pendente

Cenário: compra parcelada no cartão
  Quando o cliente prepara amount R$ 300,00 com installments 3 e credit_card_id
  Então o summary mostra 3x de R$ 100,00 (total R$ 300,00), as parcelas caem nas faturas dos meses seguintes
  E os effects trazem o limite do cartão e o total das faturas afetadas
  E installments sem credit_card_id responde invalid_input

Cenário: parcelas que não fecham em centavos
  Quando o total não divide em parcelas iguais de centavos
  Então o summary mostra o total ajustado e um warning avisa a diferença

Cenário: possível duplicata
  Dado um Movement com mesmo valor, carteira (ou cartão) e data ±1 dia
  Quando o cliente prepara um lançamento igual
  Então a prévia traz um warning de possível duplicata e continua confirmável

Cenário: entidade de outro usuário
  Quando o cliente passa wallet_id, credit_card_id, category_id ou subcategory_id de outro User
  Então a tool responde not_found, igual a um id inexistente

Cenário: wallet_id e credit_card_id juntos
  Quando o cliente informa os dois
  Então a tool responde invalid_input

Cenário: validação de valores
  Quando amount é zero, negativo, com mais de 2 casas ou acima de 999.999.999,99, ou a data está fora de 2000–2100
  Então a tool responde invalid_input

Cenário: editar movimentação
  Dado um Movement comum
  Quando o cliente chama prepare_movement_update alterando valor, data, categoria, descrição ou is_paid
  Então o summary e os changes mostram "antes → depois" de cada campo alterado e os effects o impacto no saldo
  E o confirm aplica a edição (e o pagamento ou estorno, se is_paid mudou)

Cenário: edições não permitidas
  Quando o cliente tenta editar transferência interna, pagamento ou adiantamento de fatura, ou resto de fatura
  Então a tool responde invalid_input orientando a usar o app

Cenário: transferência entre carteiras
  Quando o cliente chama prepare_internal_transfer entre duas Wallets distintas
  Então a prévia mostra as duas pernas e o impacto nos dois saldos; o confirm grava o par
  E carteiras iguais respondem invalid_input

Cenário: orçado (estimate) criar ou atualizar
  Quando o cliente chama prepare_estimate para categoria (ou subcategoria) e mês
  Então o confirm cria o orçado, ou atualiza o existente, e o summary diz qual
  E subcategoria sem orçado da categoria no mês responde invalid_input orientando a criar o da categoria

Cenário: limite do plano free
  Dado um User free no limite mensal de movimentações
  Quando o cliente prepara um lançamento
  Então a tool responde limit_reached com upgrade_url
  E o mesmo vale se o limite estourar no re-run do confirm

Cenário: saldo ou limite insuficiente
  Quando o usecase rejeita por saldo ou limite de cartão insuficiente
  Então a tool responde invalid_input com mensagem em pt-BR

Cenário: cota de prévias
  Quando uma McpConnection passa de 30 prepare_* em 1 minuto
  Então a tool responde rate_limited

Cenário: cota diária de escritas
  Dado um User com 100 escritas confirmadas no dia (America/Sao_Paulo)
  Quando o cliente prepara ou confirma mais uma
  Então a tool responde rate_limited e nada é gravado

Cenário: escrita exige finance:write
  Dado uma McpConnection só com finance:read
  Quando o cliente chama tools/call de um prepare_* ou do confirm_write
  Então a api responde HTTP 403 com WWW-Authenticate Bearer error="insufficient_scope", scope="finance:read finance:write" e resource_metadata
  E o mesmo vale para uma chamada de escrita dentro de um lote JSON-RPC
  E tools/list não mostra as tools de escrita

Cenário: tools de escrita no catálogo
  Dado uma McpConnection com finance:read e finance:write
  Quando o cliente chama tools/list
  Então os prepare_* têm readOnlyHint true e o confirm_write readOnlyHint false e destructiveHint true
  E as descrições repetem as regras críticas (nada gravado, "sim" explícito, summary idêntico)
  E o golden file de tools/list falha se algo mudar sem atualização

Cenário: log de escrita sem argumentos
  Quando uma tool de escrita é chamada
  Então o log registra tool, conexão, duração e resultado, sem argumentos nem valores

Cenário: texto vindo dos dados é sanitizado
  Dado descrições com caracteres de controle/bidi/zero-width ou imagem markdown
  Quando entram no summary, changes ou na gravação
  Então saem limpos e truncados como nas tools de leitura

Cenário: atividade da conexão
  Dado escritas confirmadas e pendentes de uma McpConnection
  Quando o User chama GET /v2/mcp/connections/:id/activity
  Então recebe só as committed, da mais recente para a mais antiga, com id, tool, summary, changes, app_url e committed_at

Cenário: paginação da atividade
  Quando o User pede limit=2 e segue o next_cursor
  Então recebe as páginas sem repetição até next_cursor null
  E limit padrão é 20, acima de 100 vale 100, limit ou cursor inválidos respondem 400

Cenário: atividade isolada por usuário
  Quando o User B pede a atividade de uma conexão do User A, ou de um id inexistente
  Então a api responde 404

Cenário: atividade de conexão revogada
  Dado uma McpConnection revogada pelo User
  Quando ele pede a atividade pelo id
  Então ainda a lê, e a conexão não aparece mais na lista de conexões (a partir da F3 ela aparece se tiver escrita confirmada; ver SPEC-013)

Cenário: limpeza das escritas
  Quando o job /jobs/mcp-cleanup roda
  Então apaga as pendentes vencidas e as escritas com mais de 12 meses
  E mantém as pendentes vigentes e as recentes

Cenário: exclusão de conta
  Quando o User exclui a conta
  Então suas escritas (WriteConfirmation) são apagadas junto das conexões
```

## Contratos consumidos/expostos

Expostos (definidos em `AYD-008@context`, não redefinidos aqui):

- **Tools de escrita** (`finance:write`): `prepare_movements`, `prepare_movement_update`,
  `prepare_internal_transfer`, `prepare_estimate` (`readOnlyHint: true`) e `confirm_write`
  (`readOnlyHint: false`, `destructiveHint: true`). Retorno estruturado + `text` curto em pt-BR.
  Entradas e saídas: AYD-008 §3, travadas no golden file.
- **Erros de tool:** `invalid_input`, `not_found`, `rate_limited`, `limit_reached` (com `upgrade_url`),
  `confirmation_not_found`, `summary_mismatch`, `conflict`.
- **HTTP:** `403 insufficient_scope` com `WWW-Authenticate` quando uma chamada de escrita chega sem
  `finance:write`.
- **Atividade (Firebase):** `GET /v2/mcp/connections/:id/activity?limit=20&cursor=` →
  `{items: [{id, tool, summary, changes: [{label, before, after}], app_url, committed_at}], next_cursor}`.
- **Job:** `/jobs/mcp-cleanup` passa a limpar também as escritas.
- `instructions` (system prompt) idêntico ao do AYD-008; conferido por diff.

Detalhes de F2 acordados para esta SPEC (dentro do contrato do AYD):

- `prepare_*` abre uma transação, monta os usecases reais sobre ela (`registry.NewRegistry(tx)`), roda,
  coleta `changes`/`effects` e dá rollback; só então insere a `WriteConfirmation` pendente (TTL 10 min)
  com os argumentos normalizados, o summary e o estado "antes". As transações internas dos usecases
  viram SAVEPOINT dentro da transação externa (`GormManager.WithTransaction` agora usa
  `db.WithContext(ctx).Transaction`). Métricas de negócio não são emitidas no dry-run
  (`metrics.WithoutBusiness`).
- `confirm_write`, numa única transação: `SELECT ... FOR UPDATE` da `WriteConfirmation` filtrada pela
  conexão; reexecuta o usecase a partir dos argumentos normalizados; compara o summary do re-run com o
  guardado (divergência = `conflict`); `UPDATE ... WHERE status = 'pending' AND expires_at > now`.
  Edição compara `updated_at` do Movement com o da prévia.
- Valor total em parcelas: `per = round2(total / n)`; quando `per * n ≠ total` o summary mostra o total
  ajustado e há warning (o domínio usa o mesmo valor por parcela).
- Carteira padrão = a única carteira do usuário; com mais de uma, `invalid_input`.
- `app_url` do orçado: `WEB_APP_URL/estimate` (rota de planejamento do web).
- Cotas: 120 tool calls/min por conexão (F1), 30 prepares/min por conexão (em memória) e 100 escritas
  confirmadas/dia por usuário (dia em America/Sao_Paulo, contado em `mcp_writes`) → `rate_limited`.
- `domain.ErrConflict` do domínio (compra em fatura já paga) sai como `invalid_input`; `conflict` fica
  reservado a mudança de estado entre prévia e confirmação.

## Modelo de dados / componentes afetados

**Migration `029_mcp_writes`** (up/down): tabela `mcp_writes` (= `WriteConfirmation`): `id`, `user_id`
(FK `users`, cascade), `connection_id` (FK `oauth_connections`, cascade), `tool`, `args`, `summary`,
`changes`, `effects`, `warnings`, `before`, `after`, `entity_ids`, `app_url`, `status`
(`pending` | `committed` | `expired`), `expires_at`, `created_at`, `committed_at`. Índices por
`(connection_id, committed_at DESC)`, `(user_id, status, committed_at)` e `expires_at` das pendentes.
**Toda consulta é escopada por conexão e `user_id`.**

**Código:**

- `internal/mcp/tools_write.go`, `write_create.go`, `write_update.go`, `write_other.go`,
  `write_env.go`, `write_format.go`, `writes.go` — tools, normalização/validação, formatação do
  summary/changes/effects, persistência da `WriteConfirmation`.
- `internal/mcp/server.go` — peek do corpo JSON-RPC (≤ 1 MiB, inclusive lote) para o 403
  `insufficient_scope`; rate limit de prepares.
- `internal/mcp/tools.go` — `Deps` com `DB` e `NewWriteServices`; `mapErr` ampliado; correção do
  fuso de datas (ver abaixo).
- `internal/mcp/safetext/` — sanitizador de texto compartilhado com `internal/mcp/oauth` (que não pode
  importar `internal/mcp`); `mcp.Sanitize` delega a ele.
- `internal/mcp/oauth/activity.go` — endpoint de atividade; `cleanup.go` — limpeza das escritas.
- `internal/bootstrap/mcp/setup.go` — `writeServices(tx)` monta os usecases sobre a transação.
- `internal/infrastructure/repository/transaction/transaction_manager.go`, `pkg/metrics/business.go`.
- `internal/mcp/catalog.go` — `CatalogVersion` 1.1.0; `testdata/tools_list.golden.json` agora cobre as
  17 tools (token com leitura e escrita).
- `docs/swagger.yaml` — atividade e também as rotas F1 que faltavam (`/v2/mcp/...`,
  `/admin/users/:id/mcp`, `/jobs/mcp-cleanup`).

**Correção de F1 incluída:** `parseDate`/`dateStr` das tools de leitura passam a tratar datas como
UTC-meia-noite (como o app); antes o primeiro dia do período era excluído, o dia seguinte incluído e a
data devolvida saía um dia antes.

## Casos de borda & fora de escopo

- Borda: confirm de prévia de outra conexão é indistinguível de id inexistente; prévia vencida e id
  inexistente respondem o mesmo `confirmation_not_found`; edição de `invoice_remainder` é rejeitada
  (além dos casos do AYD); subcategoria muda junto com a categoria (limpa se não informada); compra no
  cartão sempre pendente; lote com item inválido não cria prévia.
- Fora: excluir, recorrência, editar transferência, pagar fatura, criar categoria/carteira/cartão,
  importar extrato (system prompt orienta usar o app).
- Fora (F3): tolerância de 30 s no refresh, login recente, push de nova conexão, `Origin` → 403,
  rate limit por endpoint em `/authorize` e `/register`, limpeza Unicode da entrada, cota por usuário
  persistida para prévias. Fora (F4): remoção da flag, diretórios.
- Fora: telas "Atividade da IA" (`SPEC-005@web`, `SPEC-006@mobile`) e escolha de escopo no consentimento.

---

## Plano de implementação

> Decisão técnica não trivial vira ADR/TDR, não fica só aqui.

### Abordagem técnica

Prepare e confirm executam o **mesmo** caminho de código (os usecases existentes), só mudando o final da
transação: rollback no prepare, commit no confirm. Assim o que o usuário vê na prévia é o que o domínio
faria, inclusive limites do plano, saldo e faturas, sem duplicar regra. A `WriteConfirmation` guarda os
argumentos **normalizados** (ids resolvidos, sinal, datas, carteira padrão) e o confirm reexecuta a partir
deles, rejeitando por `conflict` se o resultado divergir da prévia.

**Deploy:** sem staging; produção atrás de `users.mcp_enabled`. A migration 029 roda na api normal
(`RUN_MIGRATIONS`) e precisa estar aplicada **antes** de o `api-mcp` receber a imagem nova.

### Passos

1. Migration `029_mcp_writes`.
2. Transação aninhada (SAVEPOINT) no `GormManager` e supressão de métricas no dry-run.
3. Ambiente de escrita: validação, lookups por usuário, efeitos, duplicatas, mapeamento de erros.
4. `prepare_movements` (parcelas, cartão), `prepare_movement_update`, `prepare_internal_transfer`,
   `prepare_estimate`, `confirm_write`.
5. 403 `insufficient_scope`, cotas, log sem argumentos.
6. Endpoint de atividade e limpeza das escritas.
7. Golden file, `CatalogVersion`, conferência do `instructions` com o AYD.
8. Testes, swagger, changelog.

### Arquivos / módulos afetados

- Ver "Modelo de dados / componentes afetados".

### Testes (ver `docs/conventions/testing.md`)

- **Aceite:** integração em Postgres real (`internal/bootstrap/mcp/writes_integration_test.go`,
  `MCP_TEST_DATABASE_URL`) para prepare/confirm, idempotência, outra conexão, vencida, summary, conflito,
  atomicidade, parcelas, transferência, estimate, limite free, cota diária, 403 e leitura do primeiro dia
  do período; `internal/mcp/oauth/oauth_integration_test.go` para atividade (isolamento, paginação,
  revogada) e limpeza. Cenários Gherkin em `test/acceptance/features` ao entrar no `SPEC-008`.
- **Unit:** table-driven de validação, formatação, mapeamento de erros, peek de corpo/403, limiter,
  helpers de data; golden de `tools/list` (17 tools).

### Checklist

- [x] Migration `029_mcp_writes` (up/down)
- [x] `GormManager.WithTransaction` com SAVEPOINT; métricas suprimidas no dry-run
- [x] `prepare_movements` (despesa/receita, carteira padrão, cartão, parcelas, duplicata, lote atômico)
- [x] `prepare_movement_update` (com `updated_at` como guarda de conflito)
- [x] `prepare_internal_transfer`
- [x] `prepare_estimate` (cria ou atualiza)
- [x] `confirm_write` (idempotente, summary, expiração, outra conexão, conflito)
- [x] 403 `insufficient_scope` (inclusive em lote) e `tools/list` filtrado
- [x] Cotas: 30 prepares/min, 100 escritas/dia (America/Sao_Paulo), `limit_reached` com `upgrade_url`
- [x] Log por chamada de escrita sem argumentos
- [x] `GET /v2/mcp/connections/:id/activity` (cursor opaco, limite 20/100, 404, revogada legível)
- [x] `/jobs/mcp-cleanup` limpa escritas pendentes vencidas e com mais de 12 meses
- [x] `CatalogVersion` 1.1.0 e golden file das 17 tools; `instructions` idêntico ao AYD (diff)
- [x] Correção de datas das tools de leitura (UTC-meia-noite)
- [x] Integração (Postgres) + unit
- [x] Swagger (atividade e rotas F1 faltantes)
- [x] `CHANGELOG.md`
- [x] `app_url` do orçado aponta para `/estimate` do web
- [ ] Deploy manual (produção, atrás da flag): aplicar a migration 029 pela api normal e só depois
      atualizar o `api-mcp` para a imagem nova
