# Kit dos diretórios de IA (Claude e ChatGPT)

Material para listar o conector do Personal Finance nos diretórios do Claude e do ChatGPT
(`AYD-008@context`, F4; `SPEC-014`). **Nada aqui é enviado automaticamente:** a submissão nos
portais é manual e fica com o owner, que copia os textos daqui, preenche os formulários e
anexa as credenciais da conta de teste diretamente nos portais.

| Arquivo | O que é |
|---|---|
| [`listing.md`](listing.md) | Textos e campos da listagem (nome, frase curta, descrição em pt-BR e en-US, categoria, URLs, ícone, endereço do servidor). |
| [`example-prompts.md`](example-prompts.md) | Prompts de teste com o resultado esperado, para os revisores rodarem na conta de teste. |
| [`checklist-claude.md`](checklist-claude.md) | Checklist de submissão no Connectors Directory do Claude, com o que o código já cobre e o que fica com o owner. |
| [`checklist-chatgpt.md`](checklist-chatgpt.md) | Checklist de submissão no diretório do ChatGPT, com a mesma divisão. |
| [`test-account.md`](test-account.md) | Roteiro para preparar a conta usada pelos revisores. |

## Antes de submeter

- Decidir o nome da listagem (**Q9** do AYD-008): "Personal Finance" e "Finanças Pessoais" são
  termos genéricos e o diretório do ChatGPT recusa nome genérico que não seja marca.
- Conferir que `api` e `api-mcp` estão na F4 em produção e que `GET /v2/mcp/connect-info`
  responde com o `mcp_url` certo.
- Conferir que as páginas públicas do web citadas na listagem existem: `/conecte-sua-ia`,
  `/privacidade` (com a seção "IAs conectadas") e `/suporte`, e o ícone `/icon.png`.
- Preparar a conta de teste ([`test-account.md`](test-account.md)).

## Depois da aprovação

Pôr a URL da listagem aprovada em `MCP_DIRECTORY_URL_CLAUDE` ou `MCP_DIRECTORY_URL_CHATGPT` na
`api` (serviço normal). O `connect-info` passa a devolver o link e web e mobile mostram o botão
"Abrir no diretório" sem nova versão do app.

Nunca ponha senha, token ou qualquer credencial real neste diretório nem em outro lugar do repo.
