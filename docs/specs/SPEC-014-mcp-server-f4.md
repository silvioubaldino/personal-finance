---
id: SPEC-014
type: spec
title: MCP server — F4: abertura geral (parte da api)
status: draft
created: 2026-12-15
updated: 2026-12-15
owner: Silvio Ubaldino
parents: [AYD-008@context]
children: []
related: [SPEC-011, SPEC-012, SPEC-013, SPEC-007@web, SPEC-008@mobile, GLO]
tags: [mcp, ai, oauth, distribution]
superseded_by: null
---

# Spec: MCP server — F4 Abrir (parte da api)

> **Escopo:** somente a **Fase F4 — Abrir** do `AYD-008@context`, sobre a F1 (`SPEC-011`), a F2
> (`SPEC-012`) e a F3 (`SPEC-013`). A F4 tira o beta: depois dela, qualquer `User` conecta. "Conecte
> sua IA" e a política de privacidade são do web (`SPEC-007@web`) e do mobile (`SPEC-008@mobile`).

## Objetivo

Abrir o conector a todos os usuários e deixá-lo pronto para os diretórios do Claude e do ChatGPT:
a api deixa de ler e escrever a flag de beta, expõe o `connect-info` público que web e mobile usam
em "Conecte sua IA", declara os metadados do servidor e annotations explícitas em todas as tools,
tira a promoção de plano do `limit_reached`, deixa claro que o app só registra (nada movimenta
dinheiro de verdade) e entrega o material de submissão dos diretórios em `docs/mcp-directories/`.

Contratos **não** são redefinidos aqui: vivem no AYD-008 (inclusive o `instructions`, literal do
AYD, e as descrições/annotations das tools, travadas pelo golden de `tools/list`).

## Critérios de aceite

```gherkin
Cenário: qualquer usuário vê e aprova o pedido de autorização
  Dado um User com users.mcp_enabled = false
  Quando ele abre GET /v2/mcp/authorize/requests/:id de um pedido pendente
  Então a api responde 200 com o pedido
  E ao aprovar com login recente a decisão é aplicada (200 com redirect_to)
  E com login antigo responde 401 reauth_required, nunca 403 "fora do beta"

Cenário: o token vale no /mcp sem a flag
  Dado um User com users.mcp_enabled = false e uma conexão aprovada
  Quando o cliente chama /mcp com o access token
  Então a chamada é atendida
  E a verificação do token é: token válido ⋈ conexão não revogada ⋈ plano vigente

Cenário: o endpoint admin da flag não existe mais
  Quando alguém chama PUT /admin/users/:id/mcp
  Então a api responde 404

Cenário: a coluna fica no banco
  Então nenhuma migration remove users.mcp_enabled nesta fase
  E nenhum código da api lê ou escreve a coluna

Cenário: connect-info público
  Quando o web ou o mobile chama GET /v2/mcp/connect-info sem login
  Então a api responde 200 com {"mcp_url": MCP_PUBLIC_BASE_URL + "/mcp", "directories": {"claude": ..., "chatgpt": ...}}
  E com o header Cache-Control "public, max-age=300"
  E a chamada do navegador passa pelo CORS da api

Cenário: diretórios no connect-info
  Dado MCP_DIRECTORY_URL_CLAUDE e MCP_DIRECTORY_URL_CHATGPT
  Quando a variável é uma URL https absoluta
  Então o diretório vem com a URL
  E vazia, ausente, não https, sem host, malformada ou com credenciais vem null (JSON null explícito)
  E nenhum desses valores impede a api de subir

Cenário: metadados do servidor no initialize
  Quando o cliente chama initialize
  Então serverInfo traz name "personal-finance", title "Personal Finance", version, uma description em pt-BR,
    websiteUrl ${WEB_APP_URL}/conecte-sua-ia e icons [{src: ${WEB_APP_URL}/icon.png, mimeType: image/png}]

Cenário: annotations explícitas
  Quando o cliente chama tools/list com finance:write
  Então toda tool declara readOnlyHint, destructiveHint e openWorldHint com true/false explícitos
  E leitura e prepare_* têm readOnlyHint true, destructiveHint false e openWorldHint false
  E confirm_write tem readOnlyHint false, destructiveHint true e openWorldHint false

Cenário: limite do plano sem upgrade
  Dado um User no free que atingiu um Limit
  Quando uma tool de escrita esbarra no limite
  Então a tool responde isError com error.code limit_reached e uma mensagem que só explica o limite do plano atual
  E o erro não traz upgrade_url nem link de plano

Cenário: o app só registra
  Então as descrições de prepare_movements, prepare_internal_transfer e confirm_write dizem que o app só registra
    e não movimenta dinheiro de verdade
  E as instructions trazem "- O app só registra: nenhuma ferramenta movimenta dinheiro de verdade." em VOCABULÁRIO
  E a linha de limit_reached das instructions é "- limit_reached: explique o limite do plano atual. Não ofereça upgrade nem links de plano."
  E o texto das instructions é idêntico ao bloco do AYD-008

Cenário: material dos diretórios
  Então docs/mcp-directories/ traz o índice, os textos da listagem (pt-BR e en-US), prompts de exemplo com
    resultado esperado, o checklist do Claude, o checklist do ChatGPT e o roteiro da conta de teste
  E nenhum arquivo traz credencial real
  E os textos da listagem (listing.md e example-prompts.md) não trazem preço, promoção nem upgrade
```

## Contratos consumidos/expostos

Expostos (definidos em `AYD-008@context`, "Abertura geral (F4)", não redefinidos aqui):

- `GET /v2/mcp/connect-info` (novo, público): `{ mcp_url, directories: { claude, chatgpt } }`,
  `Cache-Control: public, max-age=300`.
- `GET /v2/mcp/authorize/requests/:id` e `POST .../decision`: sem o `403` "fora do beta".
- `PUT /admin/users/:id/mcp`: removido.
- `/mcp`: `initialize` com `serverInfo` completo; `tools/list` com annotations explícitas e as
  descrições novas; `limit_reached` sem `upgrade_url`; `instructions` do AYD.

Consumidos: `MCP_PUBLIC_BASE_URL` e `WEB_APP_URL` (já existentes), mais as novas
`MCP_DIRECTORY_URL_CLAUDE` e `MCP_DIRECTORY_URL_CHATGPT`.

Detalhes de F4 acordados para esta SPEC (dentro do contrato do AYD):

- **Onde o `connect-info` roda:** na api normal (a que web e mobile chamam), registrado em
  `SetupPublicComponents`, antes do middleware do Firebase. A rota só depende de
  `MCP_PUBLIC_BASE_URL` (para o `mcp_url`) e das duas `MCP_DIRECTORY_URL_*`
  (`oauth.LoadConnectInfoConfig`); as demais variáveis do MCP (`WEB_APP_URL`,
  `MCP_TRUSTED_PROXIES`, `MCP_ALLOWED_REDIRECT_URIS`...) não a afetam. Se `MCP_PUBLIC_BASE_URL`
  faltar ou for inválida, a api sobe assim mesmo, loga em `warn` e a rota responde `503` (o web
  mostra "Tentar novamente"). O servidor MCP continua usando `oauth.LoadConfig` completo. O
  `api-mcp` não expõe a rota.
- **CORS:** o CORS global da api normal (`AllowAllOrigins`) já cobre a chamada do navegador; é um
  GET simples, sem header de autenticação.
- **Validação dos diretórios:** só `https` com host e sem `user:senha@`; espaços nas pontas são
  ignorados. Valor inválido vira `null` em silêncio, sem falhar o boot.
- **`users.mcp_enabled`:** a coluna fica, sem leitura nem escrita. O `JOIN users` da verificação do
  token saiu junto com a flag (a FK `oauth_connections.user_id → users(id) ON DELETE CASCADE` já
  garante o dono). A migration que remove a coluna vem depois que `api` e `api-mcp` estiverem na F4.
- **Versão do catálogo:** `CatalogVersion` 1.2.0 (descrições, annotations e `instructions` mudaram).
- **Mensagem do `limit_reached`:** continua dizendo qual limite do plano foi atingido (ex.: "limite de
  movimentações do mês no plano free atingido"), sem link nem oferta.

## Modelo de dados / componentes afetados

Sem migration.

- `internal/mcp/oauth/` — `consent.go` e `verifier.go` (sem a flag), `connections.go` e `server.go`
  (sem `setBeta`/`RegisterAdmin`), `config.go` (`MCP_DIRECTORY_URL_*`, `LoadConnectInfoConfig`,
  `ErrInvalidConfig`), `connectinfo.go` (novo).
- `internal/bootstrap/mcp/setup.go` — sem a rota admin; `SetupPublic` para o `connect-info`;
  `internal/bootstrap/setup.go` chama `SetupPublic` em `SetupPublicComponents`.
- `internal/mcp/server.go` (`serverInfo`), `catalog.go` (annotations de leitura, versão),
  `tools_write.go` (annotations e descrições), `tools.go` (`ToolError` sem `UpgradeURL`),
  `write_env.go` (`limitReached` sem link), `instructions.go`, `testdata/tools_list.golden.json`.
- `docs/mcp-directories/` (novo), `docs/swagger.yaml`, `CHANGELOG.md`.

## Casos de borda & fora de escopo

- Borda: `MCP_PUBLIC_BASE_URL` ausente na api normal → `connect-info` `503` sem derrubar a api;
  diretório com `http://`, sem host ou malformado → `null`; usuário com a flag `true` (beta antigo)
  segue funcionando igual.
- Fora: remover a coluna `users.mcp_enabled` (migration posterior); "Conecte sua IA", página pública,
  política de privacidade e o estado "fora do beta" do consentimento (web/mobile); submissão nos
  portais (manual, owner); nome da listagem (Q9); `readOnlyHint` das `prepare_*` (Q10, mantido
  `true`); carteira padrão no domínio (Q8).

---

## Plano de implementação

> Decisão técnica não trivial vira ADR/TDR, não fica só aqui.

### Abordagem técnica

Mudanças pequenas sobre o pacote `oauth` e o servidor `/mcp`, sem tabela nova. A flag sai das três
leituras (pedido, decisão, token) e a escrita sai com o endpoint admin. O `connect-info` é um
handler do `oauth.Server` registrado só na api normal, com a config do MCP carregada ali. Metadados,
annotations, descrições e `instructions` são texto de contrato: o golden de `tools/list` e um teste
de `initialize` travam o que sai.

**Deploy:** sem migration. Variáveis de ambiente:

- `MCP_PUBLIC_BASE_URL` — já existia no `api-mcp`; agora também no serviço `api` (a mesma do
  `api-mcp`), antes de publicar a imagem. Sem ela o `connect-info` responde `503`.
- `MCP_DIRECTORY_URL_CLAUDE` e `MCP_DIRECTORY_URL_CHATGPT` — novas, opcionais, no serviço `api`;
  configurar quando houver listagem aprovada (sem elas o diretório vem `null`).

Ordem do deploy:

1. **Web F4 antes da api, ou junto.** O `serverInfo` do `api-mcp` aponta `websiteUrl` para
   `WEB_APP_URL/conecte-sua-ia` e o ícone para `WEB_APP_URL/icon.png`; essas páginas precisam
   existir quando o servidor novo começar a anunciá-las.
2. **`MCP_PUBLIC_BASE_URL` no serviço `api` antes de web/mobile F4 irem ao ar.** Sem ela o
   `GET /v2/mcp/connect-info` responde `503` e as telas novas não têm o que mostrar.
3. **`api-mcp` F4 primeiro, depois `api` F4.** Com a `api` na frente, o consentimento passa a
   aprovar quem não tem a flag, e o `api-mcp` antigo (que ainda filtra por `mcp_enabled`) recusa o
   token, o que deixa o cliente num loop de reautorização. O `api-mcp` novo convive com a `api`
   antiga sem problema (quem consente ainda tem a flag).

Conferir `GET /v2/mcp/connect-info` em produção depois do deploy.

### Passos

1. Remover a flag: `consent.go` (pedido e decisão), `verifier.go` (sem `u.mcp_enabled` e sem o
   `JOIN users`), `setBeta`/`betaRequest`/`RegisterAdmin` e a rota admin no bootstrap.
2. `MCP_DIRECTORY_URL_*` no `LoadConfig`; `GET /v2/mcp/connect-info`; `SetupPublic` na api normal.
3. `serverInfo` com descrição, site e ícone (`WEB_APP_URL` já chega às `Deps`).
4. Annotations explícitas (`destructiveHint: false` em leitura e `prepare_*`).
5. `limit_reached` sem `upgrade_url`.
6. `instructions` com as duas mudanças do AYD (diff contra o bloco do AYD).
7. Descrições de `prepare_movements` e `prepare_internal_transfer` com "Só registra no app; não
   movimenta dinheiro de verdade." e de `confirm_write` com "Grava no app a escrita preparada por
   prepare_*. Só registra lançamentos: não movimenta dinheiro de verdade. A gravação é definitiva…";
   golden atualizado.
8. Kit dos diretórios em `docs/mcp-directories/`.
9. Testes, swagger, changelog.

### Arquivos / módulos afetados

- Ver "Modelo de dados / componentes afetados".

### Testes (ver `docs/conventions/testing.md`)

- **Aceite:** integração em Postgres real (`MCP_TEST_DATABASE_URL`):
  `internal/mcp/oauth/oauth_integration_test.go` (usuários de teste criados sem tocar em
  `users.mcp_enabled`, como quem nunca teve o beta, para a migration que remove a coluna não mudar
  os testes; pedido e aprovação; token válido; login antigo → `reauth_required`) e
  `internal/bootstrap/mcp/` (E2E de conectar e ler com esse usuário; `limit_reached` sem link nem
  URL).
- **Unit:** `connect-info` (com diretórios, `null` explícito, `503` sem config), `LoadConfig` dos
  diretórios (válido, vazio, só espaços, `http`, relativo, sem host, malformado, com credenciais),
  `LoadConnectInfoConfig` (ignora as demais variáveis do MCP; `MCP_PUBLIC_BASE_URL` ausente ou
  inválida → erro), rota admin → 404, `connect-info` pelo `SetupPublic` (200 com variáveis do
  servidor MCP inválidas; `503` e log `warn` sem `MCP_PUBLIC_BASE_URL` válida), fiação real de
  `internal/app` (`connect-info` responde sem login e `/v2/mcp/connections` exige login com um
  middleware de auth que sempre rejeita), `initialize` (`serverInfo` e
  `instructions`), annotations explícitas e "não movimenta dinheiro" nas três descrições,
  `mapWriteErr` sem upgrade.
- Golden de `tools/list`: `destructiveHint` nas 16 tools de leitura/prévia e as três descrições novas.

### Checklist

- [x] Flag de beta fora do pedido, da decisão e do token (`users.mcp_enabled` sem uso; coluna mantida)
- [x] `PUT /admin/users/:id/mcp` removido (404)
- [x] `GET /v2/mcp/connect-info` público, `Cache-Control: public, max-age=300`
- [x] `MCP_DIRECTORY_URL_CLAUDE`/`MCP_DIRECTORY_URL_CHATGPT` (inválido → `null`, sem falhar o boot)
- [x] `serverInfo` com `description`, `websiteUrl` e `icons`
- [x] Annotations explícitas em todas as tools
- [x] `limit_reached` sem `upgrade_url`
- [x] `instructions` idênticas ao AYD (diff conferido)
- [x] Descrições "só registra" em `prepare_movements`, `prepare_internal_transfer` e `confirm_write`
- [x] Golden de `tools/list` e `CatalogVersion` 1.2.0
- [x] Kit `docs/mcp-directories/` (README, listagem, prompts, checklists, conta de teste)
- [x] Swagger (`connect-info`; sem a rota admin e sem o `403` do beta)
- [x] `CHANGELOG.md`
- [x] `/jobs/mcp-cleanup` apaga conexões desconectadas há mais de 12 meses (com tokens), desde que
      não tenham escrita com menos de 12 meses
- [x] Testes unitários e de integração em Postgres rodam e passam
      (`go test -race ./internal/mcp/... ./internal/bootstrap/mcp/...` com `MCP_TEST_DATABASE_URL`)
- [x] Suíte de aceite rodou e passa (`ACCEPTANCE_DATABASE_URL=... go test -tags acceptance
      ./test/acceptance/...`: 169 cenários / 1455 passos); CI `acceptance` verde
- [ ] Deploy manual na ordem da seção Deploy: web F4; `MCP_PUBLIC_BASE_URL` na api normal; `api-mcp`
      F4 e depois `api` F4; conferir `connect-info`
- [x] Migration que remove `users.mcp_enabled` (PR próprio, depois do deploy da F4)
- [ ] Submissão nos diretórios (owner; ver `docs/mcp-directories/`)
