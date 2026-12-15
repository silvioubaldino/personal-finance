# Checklist — diretório do ChatGPT

Submissão pelo painel da plataforma da OpenAI (platform dashboard). A submissão é manual e fica
com o owner. Na tabela, `[x]` = já coberto pelo código/deploy da F4; `[ ]` = falta fazer (a coluna
"Quem" diz quem).

## Status

| | Item | Quem | Observação |
|---|---|---|---|
| [ ] | Verificação de identidade/empresa do nome que publica | owner | O nome do publicador aparece na listagem |
| [ ] | Projeto na plataforma com residência de dados **global** (não EU) | owner | Projeto com residência EU não submete |
| [x] | Servidor público em https | código | `api-mcp`, `<MCP_URL>` |
| [ ] | Origem do servidor fixa entre versões | owner | Domínio definitivo antes de submeter (Q3); a origem não pode mudar depois |
| [x] | Callback `https://chatgpt.com/connector_platform_oauth_redirect` na allowlist | código | Allowlist padrão de `MCP_ALLOWED_REDIRECT_URIS` |
| [ ] | Rodar o **Scan Tools** do painel | owner | Conferir que as 17 tools aparecem com o escopo de escrita aprovado |
| [x] | `readOnlyHint`, `destructiveHint` e `openWorldHint` explícitos em todas as tools | código | Golden `internal/mcp/testdata/tools_list.golden.json` |
| [ ] | Q10: `prepare_*` com `readOnlyHint: true` aceito pela revisão | owner | Justificativa pronta abaixo |
| [ ] | Credenciais de teste sem MFA, SMS ou código por e-mail | owner | [`test-account.md`](test-account.md) |
| [ ] | Login de teste testado de fora da rede de casa/escritório | owner | Ex.: celular no 4G, sem VPN |
| [x] | Prompts de teste com respostas esperadas | doc | [`example-prompts.md`](example-prompts.md) |
| [ ] | Política de privacidade completa | owner (web) | Ver abaixo |
| [x] | Minimização de dados na saída das tools | código | Ver abaixo |
| [x] | Sem upsell, sem link de upgrade ou checkout | código | `limit_reached` sem `upgrade_url` (F4); `instructions` proíbem oferecer upgrade |
| [ ] | Nome da listagem não genérico (Q9) | owner | Bloqueia a submissão |
| [ ] | Sem "MCP" nem "Plugin" no nome | owner | |
| [ ] | Contato de suporte | owner | `<WEB_APP_URL>/suporte` |
| [ ] | Países de disponibilidade | owner | Sugestão: Brasil (o app é em pt-BR e as regras são brasileiras) |
| [ ] | Textos e ícone da listagem | owner | [`listing.md`](listing.md) |

## Q10 — `readOnlyHint: true` nas `prepare_*`

O ChatGPT pede `readOnlyHint: false` para tool que grava artefato. As `prepare_*` gravam uma
prévia interna (`McpWrite` `pending`), invisível ao usuário. O AYD-008 manteve `true`; se a revisão
recusar, muda para `false` sem outra mudança de contrato (só as annotations e o golden). Texto
pronto para a revisão:

> `prepare_movements`, `prepare_movement_update`, `prepare_internal_transfer` and
> `prepare_estimate` do not change any user data. They run the real business rules inside a
> transaction that is always rolled back and return a preview (summary, before → after changes,
> effects on balances, invoices and credit limit). The only thing persisted is an internal,
> single-use confirmation record that expires in 10 minutes and is never shown to the user as
> data. The user's data changes only through `confirm_write`, which is marked
> `readOnlyHint: false, destructiveHint: true` and requires the user's explicit confirmation of
> that preview. Marking the previews read-only keeps the host's approval dialog on the one call
> that actually writes.

## Política de privacidade

O diretório pede que a política cubra: categorias de dados, finalidades, destinatários, retenção e
controles do usuário.

- [ ] Seção "IAs conectadas" (web, `SPEC-007@web`): o que a IA acessa (só com consentimento e os
      escopos escolhidos), o que guardamos (conexões, tokens como hash, escritas confirmadas com
      antes → depois, leituras em log sem argumentos), retenção (escritas e conexões desconectadas
      por 12 meses; tokens expirados por 7 dias) e controles (desconectar uma ou todas, excluir a
      conta).
- [ ] **Decisão do owner:** o resto da política não tem uma seção geral de retenção (só a das IAs
      conectadas). A revisão pode pedir retenção para todas as categorias de dados.
- [ ] Destinatários: deixar claro que os dados vão só para a IA que o usuário conectou e aprovou.

## Minimização de dados

- As tools devolvem só o necessário para a pergunta: períodos limitados a 24 meses, paginação
  (padrão 50, máximo 200) e totais calculados no servidor.
- Texto vindo dos dados sai em campo próprio, truncado e limpo (sem controle, bidi, zero-width ou
  markdown de imagem/link).
- As saídas não trazem CPF, e-mail, número de cartão nem credenciais (cartão sai só com nome,
  limite, fechamento, vencimento e fatura); as `instructions` dizem para a IA não pedir isso.
- Os dados só vão para a IA que o usuário conectou; fora isso, só operadores de infraestrutura
  (hospedagem, login, push): hospedagem no Google Cloud, login no Firebase e push pela Expo (o
  aviso de nova conexão leva o nome da IA).

## Sem promoção de plano

- `limit_reached` explica só o limite do plano atual; não traz `upgrade_url` nem oferta de plano.
- As `instructions` dizem: "limit_reached: explique o limite do plano atual. Não ofereça upgrade
  nem links de plano."
- A listagem não fala de preço, plano ou promoção.
