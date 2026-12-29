---
id: SPEC-011
type: spec
title: MCP server — F1: OAuth portado e tools de leitura (parte da api)
status: draft
created: 2026-12-14
updated: 2026-12-29
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [AYD-003@context, AYD-005@context, SPEC-004@web, GLO]
tags: [mcp, oauth, ai, security]
superseded_by: null
---

# Spec: MCP server — F1 Portar (parte da api)

> **Escopo:** somente a **Fase F1 — Portar** do `AYD-008@context`. Escrita (`prepare_*`,
> `confirm_write`, `mcp_writes`, cotas de escrita, `GET /v2/mcp/connections/:id/activity` e
> "Atividade da IA") é **F2 — SPEC futura**; endurecimento é F3; abertura geral é F4. Nada aqui
> vai a produção antes da F4.

## Objetivo

Implementar o papel da api na F1 do AYD-008: expor o servidor MCP (`/mcp`) com as tools de
**leitura** e o servidor de autorização OAuth 2.1 (portado do Rochatto, `ADR-002@rochatto`), com
identidade Firebase, flag de beta por usuário e isolamento multiusuário. O MCP é mais um cliente
do domínio: as tools chamam os usecases existentes, sem regra de negócio própria.

Contratos **não** são redefinidos aqui: vivem no AYD-008 (inclusive o `instructions`/system
prompt, que é literal do AYD e não é copiado para esta SPEC).

## Critérios de aceite

```gherkin
Cenário: PKCE S256 é obrigatório
  Dado um cliente registrado via DCR
  Quando ele chama /oauth/authorize sem code_challenge S256
  Então o pedido é rejeitado e nenhum authorization request é criado

Cenário: resource é obrigatório e deve ser o /mcp
  Quando o cliente chama /oauth/authorize sem resource, ou com resource diferente de MCP_PUBLIC_BASE_URL/mcp
  Então o pedido é rejeitado como invalid_target

Cenário: DCR só aceita redirect_uri da allowlist
  Quando um cliente registra um redirect_uri fora de MCP_ALLOWED_REDIRECT_URIS
  Então /oauth/register rejeita o registro

Cenário: authorize redireciona para o web
  Dado um pedido válido (PKCE S256, resource, redirect_uri da allowlist)
  Quando o cliente chama /oauth/authorize
  Então a api responde 302 para ${WEB_APP_URL}/conectar-ia?request_id=<id>

Cenário: resposta de autorização identifica o issuer (RFC 9207)
  Quando a api devolve ao redirect_uri do cliente um code, um access_denied ou um erro do /oauth/authorize
  Então a resposta leva iss igual ao issuer da descoberta
  E o redirect para ${WEB_APP_URL}/conectar-ia não leva iss

Cenário: sem scope pedido, só leitura
  Quando o pedido não informa scope
  Então o authorization request fica com scopes [finance:read]

Cenário: consentimento só reduz escopos
  Dado um pedido com finance:read e finance:write
  Quando o User aprova com scopes [finance:read]
  Então a McpConnection nasce só com finance:read
  E aprovar com um escopo fora do pedido é rejeitado
  E finance:read está sempre presente quando aprovado

Cenário: flag de beta bloqueia a aprovação
  Dado um User com users.mcp_enabled = false
  Quando ele aprova um authorization request
  Então a api responde 403 e nenhuma McpConnection é criada

Cenário: admin liga a flag de beta
  Quando um admin chama PUT /admin/users/:id/mcp com enabled true
  Então o User passa a poder aprovar conexões

Cenário: troca de code por tokens
  Dado um authorization request aprovado
  Quando o cliente chama /oauth/token com authorization_code e o code_verifier correto
  Então recebe access token (1 h) e refresh token (30 dias), opacos, guardados só como hash SHA-256
  E um code_verifier errado é rejeitado como invalid_grant

Cenário: rotação do refresh token
  Quando o cliente usa o refresh token em /oauth/token
  Então recebe um novo par de tokens e o refresh anterior deixa de valer

Cenário: reuso de refresh revoga a conexão
  Dado um refresh token já rotacionado
  Quando ele é apresentado de novo
  Então a McpConnection é revogada e os tokens dela deixam de valer

Cenário: reuso de authorization code revoga a conexão
  Dado um authorization code já trocado
  Quando ele é apresentado de novo
  Então a McpConnection criada por ele é revogada

Cenário: revogação imediata no /mcp
  Dado uma McpConnection com access token válido
  Quando o User chama DELETE /v2/mcp/connections/:id
  Então a próxima chamada do cliente ao /mcp responde 401

Cenário: revoke do cliente (RFC 7009)
  Quando o cliente chama /oauth/revoke com o token
  Então a conexão é revogada e a resposta é 200

Cenário: beta desligado derruba o /mcp
  Dado uma McpConnection ativa
  Quando o admin desliga users.mcp_enabled do dono
  Então a próxima chamada ao /mcp responde 401

Cenário: 401 com resource_metadata
  Quando uma chamada ao /mcp vem sem Bearer ou com token inválido
  Então a api responde 401 com WWW-Authenticate: Bearer resource_metadata="<base>/.well-known/oauth-protected-resource"

Cenário: /mcp só aceita POST
  Quando o cliente usa GET ou DELETE em /mcp
  Então a api responde 405

Cenário: isolamento entre usuários
  Dado as McpConnections do User A e do User B
  Quando o User B lista conexões
  Então vê só as suas
  E DELETE /v2/mcp/connections/:id com id do User A responde 404 e a conexão de A segue ativa
  E o authorization request de A não pode ser lido nem decidido por B (404)

Cenário: tools usam os dados do dono da conexão
  Dado duas McpConnections de usuários diferentes
  Quando cada uma chama list_movements
  Então cada resposta contém apenas Movements do respectivo dono

Cenário: tools/list filtrado por escopo
  Dado uma McpConnection só com finance:read
  Quando o cliente chama tools/list
  Então vê as tools de leitura, todas com readOnlyHint true

Cenário: get_context devolve plano e carteira padrão
  Dado um User com o claim plan "plus" no Firebase, sem Subscription
  Quando o cliente chama get_context
  Então a resposta traz hoje (America/Sao_Paulo), plano plus, Limits e uso, e a Wallet padrão

Cenário: período pago vencido
  Dado um User com o claim plan "plus" e plan_expires_at no passado
  Quando o cliente chama qualquer tool
  Então o plano considerado é free

Cenário: tool devolve estruturado e texto
  Quando o cliente chama qualquer tool de leitura
  Então a resposta traz structuredContent conforme o outputSchema e, no content, um text curto em
    pt-BR seguido do mesmo resultado em JSON

Cenário: período maior que 24 meses
  Quando o cliente pede from/to com mais de 24 meses
  Então a tool responde isError com error.code invalid_input

Cenário: paginação
  Dado mais de 50 Movements no período
  Quando o cliente chama list_movements sem limit
  Então recebe 50 itens e um cursor; limit acima de 100 responde invalid_input

Cenário: entidade de outro usuário não vaza
  Quando o cliente chama get_movement ou get_invoice com id de outro User
  Então a tool responde isError com error.code not_found, igual a um id inexistente

Cenário: totais iguais aos do app
  Quando o cliente chama get_financial_summary e get_estimates
  Então os valores usam o recorte canônico de "realizado" (AYD-003/AYD-005), os mesmos do app

Cenário: texto vindo dos dados é sanitizado
  Dado um Movement com description de 500 caracteres, caracteres de controle/bidi/zero-width e imagem markdown
  Quando ele é devolvido por uma tool
  Então a description sai com no máximo 200 caracteres, sem esses caracteres e com a imagem neutralizada

Cenário: rate limit por conexão
  Quando uma McpConnection passa de 120 tool calls em 1 minuto
  Então a tool responde isError com error.code rate_limited

Cenário: snapshot de tools/list
  Quando uma tool, descrição, annotation ou schema muda sem atualizar o golden file
  Então o teste falha

Cenário: exclusão de conta
  Quando o User exclui a conta
  Então suas McpConnections e tokens são apagados

Cenário: limpeza diária
  Quando o job /jobs/mcp-cleanup roda com x-api-key válida
  Então apaga requests vencidos, tokens expirados há mais de 7 dias, conexões nunca ativadas e clientes órfãos
```

## Contratos consumidos/expostos

Expostos (definidos em `AYD-008@context`, não redefinidos aqui):

- **Discovery:** `GET /.well-known/oauth-protected-resource` (RFC 9728) e
  `GET /.well-known/oauth-authorization-server` (RFC 8414), com
  `authorization_response_iss_parameter_supported: true` (RFC 9207).
- **OAuth:** `POST /oauth/register` (DCR público, allowlist de `redirect_uri`),
  `GET /oauth/authorize` (PKCE S256 + `resource`), `POST /oauth/token`
  (`authorization_code` | `refresh_token`), `POST /oauth/revoke`.
- **Web (Firebase):** `GET /v2/mcp/authorize/requests/:id` → `{id, client_name, redirect_host, scopes, expires_at}`;
  `POST /v2/mcp/authorize/requests/:id/decision` `{approve: bool, scopes: []}` → `{redirect_to}`.
- **Conexões (Firebase):** `GET /v2/mcp/connections` → `[{id, client_name, scopes, created_at, last_used_at}]`;
  `DELETE /v2/mcp/connections/:id`; `DELETE /v2/mcp/connections` (todas).
- **Admin:** `PUT /admin/users/:id/mcp` `{enabled}` (flag de beta).
- **Job:** `/jobs/mcp-cleanup` (`x-api-key`).
- **`/mcp`:** Streamable HTTP stateless, JSON responses; Bearer obrigatório; `instructions` = system
  prompt do AYD-008; `tools/list` filtrado por escopo.
- **Tools de leitura** (AYD-008 §3, `finance:read`, `readOnlyHint: true`): `get_context`,
  `list_wallets`, `list_categories`, `list_credit_cards`, `list_movements`, `get_movement`,
  `list_invoices`, `get_invoice`, `get_financial_summary`, `get_spending_by_category`,
  `get_estimates`, `list_recurrent_movements`. Convenções do AYD-008 §2.

Detalhes de F1 acordados para esta SPEC (dentro do contrato do AYD):

- Tokens opacos com hash SHA-256; access 1 h, refresh 30 dias, rotativo. Na F1 **qualquer** reuso de
  code ou refresh revoga a conexão (a tolerância de 30 s é F3).
- Escopos `finance:read` e `finance:write`; sem scope pedido, só `finance:read`. A escrita é opt-in e
  só é usada a partir da F2 (na F1 o escopo pode ser concedido e armazenado, mas nenhuma tool o exige).
- Env: `MCP_PUBLIC_BASE_URL` (origem https do `api-mcp`; base do `resource` e do `resource_metadata`),
  `WEB_APP_URL`, `MCP_ALLOWED_REDIRECT_URIS` (padrão
  `https://claude.ai/api/mcp/auth_callback,https://chatgpt.com/connector_platform_oauth_redirect`),
  `MODE`, `RUN_MIGRATIONS`, `DB_MAX_OPEN_CONNS`, `DB_CONN_MAX_IDLE_TIME`.
- Verify do `/mcp` em **uma query**: token válido ⋈ conexão não revogada ⋈ `users.mcp_enabled`. Sem
  cache: a revogação vale na chamada seguinte.
- Plano: claim `plan` do Firebase do dono da conexão, com a mesma regra de expiração do app
  (`authentication.EffectivePlan`), em cache por 1 minuto; falha na consulta usa o último claim lido
  e, sem nenhum, `free`.
- O `api-mcp` precisa de `GOOGLE_PROJECT_ID` e de uma service account com `firebaseauth.users.get`.
- O contexto de cada tool call recebe o `user_id` e o `AuthContext` (plano) do dono da conexão, para os
  usecases existentes funcionarem escopados e aplicarem `Limits`.
- Rate limit em memória: 120 tool calls/min por conexão → `rate_limited`. Log estruturado de cada tool
  call (tool, conexão, duração, resultado), **sem argumentos**.
- Erros de tool usados na F1: `invalid_input`, `not_found` (indistinguível entre inexistente e de outro
  usuário), `rate_limited`. Os demais códigos do AYD (`limit_reached`, `confirmation_not_found`,
  `summary_mismatch`, `conflict`) são F2.

## Modelo de dados / componentes afetados

**Migration `028_mcp_oauth`** (up/down):

- `oauth_clients` — cliente DCR (`client_id`, `client_name`, `redirect_uris`, `created_at`).
- `oauth_connections` — **= `McpConnection`**: `id`, `user_id` (FK `users`, `ON DELETE CASCADE`),
  `client_id`, `scopes`, `created_at`, `last_used_at`, `revoked_at`. **Toda consulta escopada por `user_id`.**
- `oauth_authorization_requests` — `id`, `client_id`, `redirect_uri`, `state`, `scopes`, `code_challenge`,
  `resource`, `expires_at`, `user_id`/decisão (preenchidos na decisão), `code` (hash) e `used_at`.
- `oauth_tokens` — `id`, `connection_id` (FK, cascade), `kind` (`access` | `refresh`), `token_hash`
  (SHA-256), `expires_at`, `used_at`/`rotated_at` (detecção de reuso).
- `users.mcp_enabled boolean NOT NULL DEFAULT false`.

**Código:**

- `internal/plataform/database/gormpostgres.go` — remover `fmt.Println(dataSourceName)` (vaza a senha);
  migrations só quando `RUN_MIGRATIONS != false`; pool via `DB_MAX_OPEN_CONNS` (padrão 10 em `MODE=mcp`) e
  `DB_CONN_MAX_IDLE_TIME` (2 min). O host `-pooler` do Neon é configuração de ambiente (`POSTGRES_HOST`).
- `cmd/api/main.go` — `MODE=mcp` monta só `/mcp` + OAuth + discovery + health (sem as rotas do app);
  `MODE` vazio = api normal, que também expõe as rotas Firebase `/v2/mcp/...` e `/admin/users/:id/mcp`.
- `internal/mcp/oauth/` — pacote portado do Rochatto (`rochatto-app-api/internal/oauth`) para Gin, com
  as adaptações: multiusuário (`user_id`), identidade Firebase nos `/v2/mcp/...`, escopos `finance:`,
  decisão em endpoint único, flag de beta no lugar da allowlist de e-mail.
- `internal/mcp/` — servidor `modelcontextprotocol/go-sdk`, middleware Bearer, rate limiter, sanitizador
  de texto, tools (uma por arquivo, chamando usecases) e golden file de `tools/list`.
- `internal/bootstrap/mcp/setup.go` — wiring pelo registry; registrado conforme `MODE`.
- Usecase de exclusão de conta — passo explícito apagando conexões/tokens (além do cascade).
- Admin existente — endpoint `PUT /admin/users/:id/mcp`.
- `docs/swagger.yaml` — rotas `/v2/mcp/...`, `/admin/users/:id/mcp`, `/jobs/mcp-cleanup`.

## Casos de borda & fora de escopo

- Borda: aprovar com a flag desligada → 403; `decision` em request vencido, já decidido ou de outro User →
  404; `approve: false` devolve `redirect_to` com `error=access_denied`; `redirect_uri` sempre revalidado
  contra a allowlist no authorize; datas comparadas no fuso `America/Sao_Paulo`.
- Fora (**F2 — SPEC futura**): `prepare_*`, `confirm_write`, `mcp_writes`/`WriteConfirmation`, cotas de
  escrita (30 prévias/min, 100 escritas/dia), `403 insufficient_scope` em escrita,
  `GET /v2/mcp/connections/:id/activity`, "Atividade da IA".
- Fora (F3): tolerância de 30 s no refresh, login recente, push de nova conexão, `Origin` → 403, rate limit
  por endpoint em `/authorize` e `/register`, CORS por endpoint, limpeza Unicode da entrada.
- Fora (F4): remoção da flag, diretórios, "Conecte sua IA". Fora também: clientes web/mobile
  (`SPEC-004@web` cobre `/conectar-ia` e telas) e atualização do `architecture.md` (só quando a F1 for a produção).

---

## Plano de implementação

> Decisão técnica não trivial (OAuth próprio vs. WorkOS, `api-mcp` separado) vira ADR/TDR, não fica só aqui.

### Abordagem técnica

Mesma imagem, dois modos: `MODE=mcp` (serviço `api-mcp`, só MCP/OAuth/health) e api normal (rotas Firebase
de consentimento e conexões). O pacote OAuth do Rochatto é portado para Gin e tornado multiusuário; o
`/mcp` autentica por token opaco com uma query de verify e injeta `user_id` + `AuthContext` no `ctx`, de
modo que os usecases e `BuildBaseQuery` funcionem sem mudança. Tools são adaptadores finos (parse →
usecase → `structuredContent` + `text`), com sanitização central de texto e limites de período/página.
O golden file de `tools/list` trava descrições, annotations e schemas (contrato versionado no AYD).

### Passos

1. Pré-requisitos de plataforma: remover o `Println` da DSN, `RUN_MIGRATIONS`, pool configurável.
2. `MODE` em `cmd/api/main.go` e bootstrap do MCP.
3. Migration `028_mcp_oauth` + `users.mcp_enabled`.
4. Portar `internal/mcp/oauth` (DCR, authorize, token, revoke, discovery) com as adaptações.
5. Endpoints Firebase `/v2/mcp/...`, conexões e `PUT /admin/users/:id/mcp`; passo no delete account.
6. Job `/jobs/mcp-cleanup`.
7. Endpoint `/mcp`: SDK stateless, verify em uma query, 401 com `resource_metadata`, 405, `instructions`,
   filtro por escopo, rate limit, log.
8. Sanitizador de texto e as 12 tools de leitura com `outputSchema`.
9. Golden file de `tools/list`, testes, swagger, changelog.
10. Deploy manual em produção, atrás da flag `mcp_enabled` (checklist abaixo).

### Arquivos / módulos afetados

- Ver "Modelo de dados / componentes afetados"; testes em `internal/mcp/...` e
  `internal/infrastructure/api/` (handlers `/v2/mcp`).

### Testes (ver `docs/conventions/testing.md`)

- **Aceite (mapeia os critérios acima):** um teste por cenário; a suíte de **integração OAuth portada do
  Rochatto** cobre PKCE, `resource`, rotação, reuso revoga, revogação imediata no `/mcp` e isolamento entre
  usuários (requer Postgres/Docker). Cenários Gherkin em `test/acceptance/features` ao entrar no `SPEC-008`.
- **Unit/integração:** unit table-driven de cada tool (escopo por usuário, períodos, paginação, erros),
  sanitizador, rate limiter, verify de token, middleware 401/405; **snapshot (golden file) de `tools/list`**.

### Checklist

- [x] `fmt.Println(dataSourceName)` removido; `RUN_MIGRATIONS=false` pula migrations; pool configurável
- [x] `MODE=mcp` sobe só MCP + OAuth + health; `MODE` vazio expõe também `/v2/mcp/...`
- [x] Migration `028_mcp_oauth` (up/down) e `users.mcp_enabled`
- [x] `internal/mcp/oauth` portado (DCR + allowlist, authorize PKCE/resource, token, revoke, discovery)
- [x] `iss` em toda resposta de autorização e anunciado na descoberta (RFC 9207); na decisão, atendida pela
      api normal, o issuer sai do `resource` gravado no pedido
- [x] `GET/POST /v2/mcp/authorize/requests/:id[/decision]` com flag de beta (403) e escopos só reduzindo
- [x] `GET/DELETE /v2/mcp/connections[/:id]` (outro usuário → 404) e `PUT /admin/users/:id/mcp`
- [x] Exclusão de conta apaga conexões e tokens (FK `ON DELETE CASCADE` a partir de `users`)
- [x] Job `/jobs/mcp-cleanup`
- [x] `/mcp`: Bearer, 401 `resource_metadata`, 405, verify em uma query, `instructions`, filtro por escopo
- [x] Rate limit 120/min por conexão e log por tool call sem argumentos
- [x] 12 tools de leitura com `title`, `readOnlyHint`, `outputSchema`, `structuredContent` + `text`
- [x] Sanitização de texto (`description` ≤ 200) e limites (24 meses, `limit` 50/100 + `cursor`)
- [x] Golden file de `tools/list`
- [x] Suíte de integração OAuth portada + unit das tools (handler/paginação/período/sanitizador) + e2e com as 12 tools no Postgres
- [x] `CHANGELOG.md`
- [x] Swagger (rotas `/v2/mcp/...`, `/admin/users/:id/mcp` e `/jobs/mcp-cleanup` documentadas junto da F2)
- [ ] Deploy manual (produção, atrás da flag): Cloud Run `api-mcp`, mesma imagem, `MODE=mcp`, `RUN_MIGRATIONS=false`,
      max-instances 1, min 0, concorrência 80, timeout 60 s; `POSTGRES_HOST` com `-pooler`; envs
      `MCP_PUBLIC_BASE_URL`, `WEB_APP_URL`, `MCP_ALLOWED_REDIRECT_URIS`
