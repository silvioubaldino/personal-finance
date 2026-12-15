---
id: SPEC-013
type: spec
title: MCP server — F3: endurecimento (parte da api)
status: draft
created: 2026-12-15
updated: 2026-12-15
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [SPEC-011, SPEC-012, SPEC-006@web, SPEC-007@mobile, GLO]
tags: [mcp, ai, security, oauth]
superseded_by: null
---

# Spec: MCP server — F3 Endurecer (parte da api)

> **Escopo:** somente a **Fase F3 — Endurecer** do `AYD-008@context`, sobre a F1 (`SPEC-011`) e a F2
> (`SPEC-012`). Abertura geral é F4. Nada aqui vai a produção antes da F4: segue atrás de
> `users.mcp_enabled`. Plano por claim do Firebase fica fora (o `/mcp` segue com o plano só pela
> `Subscription`).

## Objetivo

Fechar na api as mitigações de segurança que o AYD-008 marca como F3: tolerância de 30 s no refresh,
login recente no consentimento, push de nova conexão, lista de conexões com as desconectadas (para a
"Atividade da IA" delas), limpeza Unicode na entrada, `Origin` → 403 e CORS por endpoint, rate limit por
IP, `govulncheck` no CI e a revisão de segurança dedicada de `internal/mcp/**` e `/v2/mcp/**`.

Contratos **não** são redefinidos aqui: vivem no AYD-008 (PR de contexto
`personal-finance-context#23`).

## Critérios de aceite

```gherkin
Cenário: refresh reusado dentro de 30 s emite um novo par
  Dado um refresh token rotacionado há 30 s ou menos
  Quando o cliente o usa de novo em /oauth/token
  Então recebe um novo par (access 1 h + refresh 30 dias) com os mesmos escopos
  E nada é revogado: os tokens emitidos antes seguem válidos

Cenário: refresh reusado depois de 30 s revoga a conexão
  Dado um refresh token rotacionado há mais de 30 s
  Quando o cliente o usa de novo
  Então a api responde invalid_grant e revoga a conexão e seus tokens

Cenário: a tolerância não desliza
  Dado um refresh token rotacionado e reusado 20 s depois
  Quando é reusado de novo 11 s depois (31 s da rotação)
  Então responde invalid_grant e revoga a conexão

Cenário: reuso de code revoga sempre
  Dado um code já trocado
  Quando o cliente o troca de novo, mesmo logo em seguida
  Então responde invalid_grant e revoga a conexão

Cenário: aprovar exige login recente
  Dado um pedido de autorização pendente
  Quando o User envia a decisão approve true com auth_time do ID token de até 5 minutos
  Então a decisão é aplicada
  E com auth_time mais antigo, ausente ou zerado responde 401 {"error": "reauth_required"}
  E nada é decidido: o pedido segue pendente e pode ser aprovado depois de reautenticar

Cenário: negar não exige login recente
  Quando o User envia approve false com login antigo
  Então a negação é aplicada

Cenário: push de nova conexão
  Dado um User com devices registrados
  Quando ele aprova um pedido
  Então a api envia push a todos os devices com título "Nova IA conectada",
    corpo "<client_name> foi conectada ao seu Personal Finance. Não foi você? Toque para desconectar."
    e data {"type": "mcp_connection_created", "connection_id": "<uuid>"}
  E negar ou ter a aprovação recusada por reauth_required não envia push
  E falha no push (ou sem devices) não falha a decisão: só log

Cenário: lista de conexões inclui as desconectadas com atividade
  Dado conexões ativas e desconectadas
  Quando o User chama GET /v2/mcp/connections
  Então cada item traz revoked_at (null = ativa; RFC 3339 = desconectada)
  E entram todas as ativas e as desconectadas com ao menos uma escrita committed, revogadas há até 12 meses
  E desconectada sem escrita committed, ou revogada há mais de 12 meses, não aparece
  E vêm primeiro as ativas (last_used_at desc, nulos por último, depois created_at desc) e depois as
    desconectadas (revoked_at desc)

Cenário: conexão desconectada
  Dado uma conexão desconectada com atividade
  Quando o User pede GET /v2/mcp/connections/:id/activity
  Então lê a atividade como a de uma ativa
  E DELETE /v2/mcp/connections/:id nela responde 404
  E DELETE /v2/mcp/connections revoga só as ativas

Cenário: limpeza Unicode no client_name do DCR
  Quando o cliente registra client_name com controle, bidi, zero-width, Unicode Tags ou markdown de imagem/link
  Então o nome é gravado e devolvido limpo (sem truncar); vazio depois de limpo vira "sem nome"
  E mais de 100 caracteres depois de limpo responde invalid_client_metadata
  E nomes já gravados sujos saem limpos no consentimento, na lista e no push

Cenário: limpeza Unicode na entrada das tools de escrita
  Quando prepare_movements, prepare_movement_update ou prepare_internal_transfer recebem description suja
  Então o summary, os changes, os argumentos guardados na prévia e o Movement gravado trazem o texto limpo

Cenário: Origin fora da allowlist
  Quando uma chamada a /mcp, /oauth/token, /oauth/register ou /oauth/revoke traz Origin fora de
    https://claude.ai, https://claude.com, https://chatgpt.com e WEB_APP_URL
  Então a api responde 403 sem cabeçalhos CORS
  E sem Origin (servidor→servidor) a chamada passa

Cenário: CORS por endpoint
  Então /.well-known/* responde Access-Control-Allow-Origin * sem credenciais
  E /oauth/token|register|revoke e /mcp respondem o Origin da allowlist (e só ele), sem Allow-Credentials,
    inclusive no preflight OPTIONS
  E /oauth/authorize não tem CORS

Cenário: rate limit por IP
  Quando um mesmo IP passa de 30/min em /oauth/authorize, 60/min em /oauth/register, 120/min em /oauth/token ou 60/min em /oauth/revoke
  Então a api responde 429 com Retry-After
  E outro IP não é afetado
  E o IP vem do X-Forwarded-For pelo proxy confiável do Gin: um X-Forwarded-For forjado pelo cliente não
    troca a chave do limite

Cenário: limite de clientes órfãos por IP no DCR
  Dado um IP com 20 clientes órfãos (registrados e nunca ativados) na última hora
  Quando ele chama POST /oauth/register
  Então a api responde 429 rate_limited com Retry-After até o órfão mais antigo completar 1 h
  E outro IP não é afetado, cliente ativado deixa de contar e cliente antigo sem IP não conta
  E o teto global de 500 órfãos segue como está

Cenário: govulncheck no CI
  Quando o CI roda
  Então o job govulncheck ./... falha o build com vulnerabilidade alcançável
```

## Contratos consumidos/expostos

Expostos (definidos em `AYD-008@context`, não redefinidos aqui):

- `POST /v2/mcp/authorize/requests/:id/decision`: `401 {"error": "reauth_required"}` com `approve: true` e
  login antigo; push na aprovação.
- `GET /v2/mcp/connections`: novo campo `revoked_at`, mais as desconectadas com atividade.
- `POST /oauth/token` (`refresh_token`): tolerância de 30 s.
- `POST /oauth/register`: `client_name` limpo; `429` por IP com 20 clientes órfãos (decisão do dono, ainda fora do AYD).
- `429` com `Retry-After` em `/oauth/authorize|register|token`; `403` por `Origin`; CORS por endpoint.

Consumidos: ID token do Firebase (`auth_time`); infra de push existente (Expo, `user_devices`).

Detalhes de F3 acordados para esta SPEC (dentro do contrato do AYD):

- **Tolerância:** a janela conta da primeira rotação (`rotated_at`) e não desliza; dentro dela o refresh
  antigo não regrava `rotated_at`. A linhagem pode bifurcar (dois pares válidos) até o próximo reuso
  fora da janela, que revoga a conexão. Reuso de `code` não tem tolerância.
- **Login recente:** a decisão lê `auth_time` do ID token (exposto no `AuthContext.AuthTime` pelo
  middleware do Firebase). Ausente ou zerado é tratado como antigo. A checagem vem depois de 404/409 e da
  checagem do beta (fora do beta responde 403, não `reauth_required`) e antes de gravar qualquer coisa.
- **Push:** síncrono, depois do commit da decisão, com timeout de 5 s (Cloud Run pode estrangular CPU
  depois da resposta, então não é goroutine solta). O nome do cliente vai limpo (≤ 100). Tokens que o
  Expo marca como inválidos são apagados, como no push de lembrete.
- **Lista:** as desconectadas entram pela existência de `mcp_writes` `committed` da conexão e do usuário;
  a janela de 12 meses é sobre `revoked_at`.
- **Limpeza Unicode:** o sanitizador é o `safetext.Clean` da saída. As tools de escrita já limpavam
  `description` na normalização (F2); a F3 trava isso com teste nas três tools e leva a limpeza ao
  `client_name` do DCR. A limpeza roda antes do limite de 100 caracteres; na saída (consentimento, lista,
  push) também, para cobrir clientes registrados antes da F3.
- **Origin/CORS:** allowlist única (`oauth.Config.OriginAllowed`) usada pelo `/mcp` e pelo `/oauth/*`.
  `Access-Control-Allow-Origin` devolve o `Origin` da allowlist (com `Vary: Origin`) e expõe
  `WWW-Authenticate` e `Retry-After`; nunca `Allow-Credentials`.
- **IP do cliente:** `MCP_TRUSTED_PROXIES` (CIDRs/IPs separados por vírgula; padrão `169.254.0.0/16`,
  `127.0.0.1/32`, `::1/128`) alimenta `SetTrustedProxies` do Gin, e só `X-Forwarded-For` é lido
  (`RemoteIPHeaders`). O Cloud Run acrescenta o IP real à direita do `X-Forwarded-For`; o Gin devolve o
  primeiro IP não confiável da direita para a esquerda, então entradas forjadas à esquerda não valem.
  Se um balanceador do Google passar a ficar na frente, a faixa dele entra em `MCP_TRUSTED_PROXIES`.
- **Órfãos por IP no DCR:** `oauth_clients.registered_ip` (IP confiável, o mesmo do rate limit) guarda
  de onde veio o registro. Órfão = cliente sem conexão, mesma definição do teto global e da limpeza;
  vale a janela do teto global (1 h, o `orphanClientTTL`). Com `MCP_DCR_ORPHANS_PER_IP` (padrão 20)
  ou mais órfãos do IP na janela, `/oauth/register` responde `429` com `Retry-After` até o mais antigo
  sair da janela. Clientes antigos sem IP não contam. O teto global de 500 continua.
- **Rate limit por IP:** janela deslizante em memória (`internal/mcp/ratelimit`, o mesmo do limite por
  conexão, agora genérico). `Retry-After` em segundos até a entrada mais antiga sair da janela.
  `/oauth/revoke` também tem limite por IP (60/min, decisão do dono, ainda fora do AYD), além de `Origin`/CORS.

## Modelo de dados / componentes afetados

Migration `030_oauth_clients_registered_ip` (up/down): coluna `registered_ip` (nullable) e índice parcial em
`oauth_clients`.

- `internal/mcp/oauth/` — `guard.go` (Origin, CORS, rate limit por IP), `token.go` (tolerância),
  `consent.go` (login recente, push, nome limpo), `connections.go` (lista com desconectadas),
  `register.go` (client_name limpo), `config.go` (`OriginAllowed`, `MCP_TRUSTED_PROXIES`),
  `server.go` (rotas, `ConnectionNotifier`).
- `internal/mcp/server.go` — `/mcp` usa a allowlist compartilhada, CORS e preflight.
- `internal/mcp/ratelimit/` — limitador genérico (por UUID de conexão e por IP).
- `internal/plataform/authentication/` — `AuthContext.AuthTime` a partir do `auth_time` do ID token.
- `internal/usecase/mcp_connection_usecase.go` — push de nova conexão; `internal/infrastructure/push`
  ganha `SendWithData`.
- `internal/bootstrap/mcp/setup.go` — notificador na api normal; proxies confiáveis no `api-mcp`.
- `.github/workflows/govulncheck.yml` e `make vulncheck`.
- `docs/swagger.yaml` — `revoked_at`, `401 reauth_required`, `409` da decisão.

Mudança de comportamento em relação à F2: a conexão revogada **passa** a aparecer na lista quando tem
escrita `committed` (o cenário "atividade de conexão revogada" da `SPEC-012` dizia que sumia).

## Casos de borda & fora de escopo

- Borda: exatamente 30 s da rotação ainda é tolerado, e exatamente 5 min de login ainda é recente;
  conexão aprovada mas nunca ativada (sem token) não aparece na lista; `DELETE` de conexão já
  desconectada continua 404; usuário fora do beta aprovando recebe 403, não `reauth_required`; push sem
  devices é no-op.
- Fora: plano por claim do Firebase, remoção da flag e diretórios (F4); telas e reautenticação no web
  (`SPEC-006@web`) e push/tela no mobile (`SPEC-007@mobile`); "desconectar todas" na interface (a api já
  tem `DELETE /v2/mcp/connections`); purga de conexões revogadas antigas (ver pendências).

---

## Plano de implementação

> Decisão técnica não trivial vira ADR/TDR, não fica só aqui.

### Abordagem técnica

Mudanças pequenas e locais sobre o pacote `oauth` e o handler `/mcp`, sem tabela nova. O que é
transversal (allowlist de `Origin`, CORS, limite por IP) fica em `guard.go` e é aplicado por rota; o
limitador em memória do F2 virou genérico para servir a conexão (UUID) e o IP (string). O login recente
usa o `auth_time` que o Firebase já põe no ID token, exposto no `AuthContext`. O push entra por uma
interface estreita (`ConnectionNotifier`) implementada por um usecase sobre a infra de push existente,
ligada só na api normal (onde roda a decisão).

**Deploy:** a migration 030 roda na api normal (`RUN_MIGRATIONS`) e deve estar aplicada **antes** de o
`api-mcp` receber a imagem nova. `MCP_DCR_ORPHANS_PER_IP` é opcional. `MCP_TRUSTED_PROXIES` é opcional (o padrão cobre o Cloud Run sem
balanceador); conferir nos logs do `api-mcp` que o rate limit enxerga IPs diferentes por cliente antes de
abrir a F4.

### Passos

1. `auth_time` no `AuthContext`.
2. Tolerância de 30 s no refresh.
3. Login recente + push na decisão; `SendWithData` no cliente Expo; usecase `McpConnection`.
4. Lista de conexões com `revoked_at` e as desconectadas com atividade.
5. Limpeza do `client_name` (entrada do DCR e saída).
6. Allowlist única, `Origin` → 403, CORS por endpoint (`/mcp`, `/oauth/*`, discovery).
7. Limitador genérico, rate limit por IP, proxy confiável no Gin.
8. Workflow `govulncheck` e `make vulncheck`.
9. Revisão de segurança (abaixo).
10. Testes, swagger, changelog.

### Arquivos / módulos afetados

- Ver "Modelo de dados / componentes afetados".

### Testes (ver `docs/conventions/testing.md`)

- **Aceite:** integração em Postgres real (`MCP_TEST_DATABASE_URL`) em
  `internal/mcp/oauth/oauth_integration_test.go` (tolerância e não deslizar, reuso de code, login recente,
  push, lista/ordem/12 meses, desconectada, DCR limpo, nome sujo legado) e em
  `internal/bootstrap/mcp/` (engine: `Origin`/CORS/IP e limpeza das três tools de escrita).
- **Unit:** `ratelimit`, `OriginAllowed`/`LoadConfig`, guarda HTTP de `Origin`/CORS/429 (`guard_test.go`),
  CORS do `/mcp`, usecase `McpConnection`, `SendWithData`, `authTimeFromToken`.
- Golden de `tools/list`: sem mudança (nenhuma tool nem `instructions` mudou).

### Checklist

- [x] `auth_time` no `AuthContext`
- [x] Refresh: tolerância de 30 s (sem deslizar); reuso de code sem tolerância
- [x] Login recente (≤ 5 min) na aprovação → `401 reauth_required`, pedido segue pendente
- [x] Push "Nova IA conectada" na aprovação (falha só loga)
- [x] `GET /v2/mcp/connections` com `revoked_at`, regras de inclusão e ordem
- [x] Limpeza Unicode do `client_name` (DCR e saída) e teste das três tools de escrita
- [x] `Origin` → 403 em `/mcp` e `/oauth/token|register|revoke`
- [x] CORS por endpoint (discovery `*`; token/register/revoke e `/mcp` só allowlist; authorize sem CORS)
- [x] Limite de clientes órfãos por IP no DCR (`MCP_DCR_ORPHANS_PER_IP`, migration 030)
- [x] Rate limit por IP (30/60/120 por minuto; revoke 60), `429` + `Retry-After`, proxy confiável no Gin
- [x] Job `govulncheck` no CI (`.github/workflows/govulncheck.yml`, `make vulncheck`)
- [x] Revisão de segurança dedicada; achados altos corrigidos; baixos listados
- [x] Integração (Postgres) + unit
- [x] Swagger (`revoked_at`, `401 reauth_required`, `409`)
- [x] `CHANGELOG.md`
- [ ] Rodar `govulncheck ./...` no CI e tratar o que aparecer (não foi possível rodar local: o host
      `vuln.go.dev` é bloqueado no ambiente de desenvolvimento)
- [ ] Deploy manual (produção, atrás da flag): migration 030 antes do `api-mcp`; conferir IPs distintos no rate limit do
      `api-mcp` e ajustar `MCP_TRUSTED_PROXIES` se houver balanceador na frente

---

## Revisão de segurança (F3)

Escopo: `internal/mcp/**` (oauth, tools, escrita) e as rotas `/v2/mcp/**`, contra a tabela de ameaças do
AYD-008. Método: leitura dirigida do fluxo (registro → authorize → decisão → token → `/mcp` → escrita →
revogação), das consultas SQL (escopo por `user_id`/conexão) e dos pontos de entrada de texto, mais os
testes novos. Nenhum achado de severidade alta ficou aberto.

### Cobertura da tabela de ameaças

| Ameaça (AYD) | Situação |
|---|---|
| Prompt injection pelos dados | Saída limpa desde a F1; entrada das tools de escrita limpa na normalização (F2), agora travada por teste; `client_name` limpo (F3) |
| Injeção cruzada / auto-confirmação | `summary` idêntico, uso único preso à conexão, cotas e atividade (F2); push de nova conexão (F3) |
| Exfiltração pelo host | Sem canal de saída no servidor; markdown neutralizado; sem achados |
| Cliente falso / phishing | Allowlist de `redirect_uri`, escrita opt-in; F3 soma login recente, push e `client_name` limpo |
| Roubo de token | Opaco + hash, 1 h, rotação com detecção de reuso; F3 adiciona a tolerância de 30 s sem deslizar |
| Confused deputy / IDOR | Consultas de conexões, atividade e escritas filtram por `user_id`; `not_found` indistinguível; token com `resource` próprio; sem achados |
| DNS rebinding / DoS | F3: `Origin` → 403 em `/mcp` e `/oauth/*`, CORS por endpoint, rate limit por IP |
| Dependência vulnerável | F3: job `govulncheck` |
| Rug pull | Golden de `tools/list` e `instructions` conferido (F2) |
| LGPD | Cascata de exclusão de conta coberta na F2 |

### Achados corrigidos neste PR

| # | Sev. | Achado | Correção |
|---|---|---|---|
| 1 | Alta | Consentimento aprovável com ID token antigo (sessão roubada ou esquecida conectaria uma IA) | Login recente ≤ 5 min na aprovação |
| 2 | Alta | `/oauth/token|register|revoke` sem checagem de `Origin` e sem CORS definido; `/mcp` sem preflight | Allowlist única, `403`, CORS por endpoint |
| 3 | Alta | `/oauth/authorize|register|token` sem limite por IP (DoS e enumeração) | Rate limit por IP com `Retry-After`; IP só via proxy confiável (nunca o `X-Forwarded-For` cru) |
| 4 | Média | `client_name` do DCR sem limpeza, exibido no consentimento (phishing com bidi/zero-width/markdown) e agora no push | Limpeza na entrada e na saída (cobre registros antigos) |
| 5 | Média | Reuso de refresh concorrente legítimo revogava a conexão (queda de serviço por corrida de clientes) | Tolerância de 30 s, sem deslizar |
| 6 | Média | Cota diária (sobra da F2): confirmações simultâneas liam a mesma contagem e passavam de 100/dia | `pg_advisory_xact_lock` por usuário antes da contagem, na mesma transação |
| 7 | Baixa | Status `expired` (sobra da F2) nunca era gravado; prévia vencida ficava `pending` | Confirmar prévia vencida grava `expired` e responde `confirmation_not_found`; o job apaga `pending` e `expired` vencidos |
| 8 | Baixa | Push de nova conexão síncrono atrasava a resposta do consentimento (até 5 s) | Envio em goroutine com contexto sem cancelamento e o mesmo timeout |
| 9 | Baixa | Rate limit e teto de órfãos por IP contornáveis girando endereços IPv6 | Chave por IPv6 /64; IPv4 mapeado vira IPv4 |

### Pendências (baixas ou de decisão) — não bloqueiam este PR

| # | Sev. | Pendência | Sugestão |
|---|---|---|---|
| P1 | Média | **Resolvido.** Teto global de 500 clientes órfãos: um IP enchia o teto em ~9 min e bloqueava novos registros por até 1 h | Limite de 20 órfãos por IP na janela do teto (`MCP_DCR_ORPHANS_PER_IP`); o teto global fica como defesa contra muitos IPs |
| P2 | Baixa | **Resolvido.** `/oauth/revoke` sem limite por IP | Limite de 60/min por IP, mesmo limitador dos demais |
| P3 | Baixa | Conexões revogadas não são apagadas (só as escritas, aos 12 meses); a lista as esconde depois da janela, mas as linhas ficam | Estender `/jobs/mcp-cleanup` para apagar revogadas há > 12 meses |
| P4 | Baixa | A linhagem de refresh pode bifurcar dentro dos 30 s (dois pares válidos), como o contrato prevê; um token roubado e usado nessa janela não é detectado | Aceito pelo AYD; observar métricas de `TOKEN_REUSE` |
| P5 | Baixa | Limitadores em memória valem por instância (exatos com `max-instances` 1) e o mapa de chaves não tem teto duro (varredura a cada 1 s acima de 1024 chaves) | Revisar se o teto de instâncias subir |
| P6 | Baixa | O CORS global da api normal (`AllowAllOrigins`, TODO antigo) cobre também `/v2/mcp/*`; sem cookies e com token em header, não há CSRF, mas amplia a superfície | Restringir a allowlist da api normal (fora do MCP) |
| P7 | Baixa | **Resolvido.** `invalid_redirect_uri` do DCR ecoava o URI recebido na mensagem de erro | Mensagem fixa |
| P8 | Alta | Primeiro run do `govulncheck` no CI falhou: vulnerabilidades alcançáveis na stdlib do Go 1.25 (correções só no 1.26.x) e em `x/net`, `grpc` e `otel`. O job passou a usar `1.25.x` (mesma linha do `Dockerfile`), o que não basta | PR próprio: Go 1.26.12+ no `go.mod` e no `Dockerfile`, subir `x/net`, `grpc`, `otel` e `google.golang.org/adk` juntos (o `otel/log` novo quebra o `adk` v0.6.0) |
