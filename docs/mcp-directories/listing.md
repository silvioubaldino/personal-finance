# Listagem nos diretórios

Textos e campos para os formulários do Claude e do ChatGPT. `<WEB_APP_URL>` é a origem do web em
produção (a mesma variável `WEB_APP_URL` da api) e `<MCP_URL>` é o `mcp_url` devolvido por
`GET /v2/mcp/connect-info` (`MCP_PUBLIC_BASE_URL` + `/mcp`).

Os textos não falam de preço, plano, promoção nem upgrade: os dois diretórios recusam isso na
listagem.

## Nome

**Pendente (Q9 do AYD-008).** "Personal Finance" e "Finanças Pessoais" são termos genéricos; o
diretório do ChatGPT recusa nome genérico que não seja marca, e nenhum dos dois aceita "MCP" ou
"Plugin" no nome. Decidir a marca antes de submeter e usar o mesmo nome nos dois diretórios.

- Nome: `<NOME DA MARCA>` (até 100 caracteres no Claude)
- Slug permanente (Claude): `<slug-da-marca>`. Não muda depois de publicado.

## Frase curta (até 200 caracteres)

- **pt-BR:** Consulte e registre suas finanças do Personal Finance conversando: gastos, faturas do
  cartão, saldos e planejamento do mês, sempre com a sua confirmação antes de gravar.
- **en-US:** Check and record your Personal Finance data by chatting: spending, credit card
  invoices, balances and monthly budget, always with your confirmation before anything is saved.

## Descrição (até 2000 caracteres)

### pt-BR

Conecte sua conta do Personal Finance e converse com a IA sobre o seu dinheiro.

O que dá para fazer:

- Perguntar quanto entrou e saiu no mês, quanto foi gasto por categoria e como está o planejamento
  do mês (orçado × realizado), com os mesmos números do app.
- Ver saldos das carteiras, cartões de crédito, faturas abertas e parcelas.
- Registrar gastos e receitas falando ("gastei 42 no almoço"), inclusive compras parceladas no
  cartão, transferências entre as suas próprias carteiras e valores do planejamento do mês.
- Corrigir uma movimentação já registrada (valor, data, categoria, descrição).

Como funciona:

- Você escolhe no consentimento se a IA pode só ler ou também registrar. Registrar é opcional e
  vem desmarcado.
- Toda escrita tem duas etapas: a IA mostra uma prévia com o que vai mudar e só grava depois do seu
  "sim". Nada é excluído por aqui.
- O app só registra: nenhuma ferramenta movimenta dinheiro de verdade, faz pagamentos ou
  transferências bancárias.
- Você vê o que cada IA registrou em Configurações → "IAs conectadas" e pode desconectar quando
  quiser.

É preciso ter uma conta no Personal Finance.

### en-US

Connect your Personal Finance account and talk to your AI about your money.

What you can do:

- Ask how much came in and went out this month, how much you spent per category and how your
  monthly budget is doing (planned vs. actual), with the same numbers as the app.
- See wallet balances, credit cards, open invoices and installments.
- Record expenses and income by chatting ("I spent 42 on lunch"), including credit card
  installment purchases, transfers between your own wallets and monthly budget amounts.
- Fix a movement you already recorded (amount, date, category, description).

How it works:

- At consent you choose whether the AI can only read or also record. Recording is optional and
  unchecked by default.
- Every write has two steps: the AI shows a preview of what will change and only saves after your
  "yes". Nothing is deleted from here.
- The app only records: no tool moves real money, makes payments or bank transfers.
- See what each AI recorded under Settings → "IAs conectadas" (Connected AIs) and disconnect at any time.

A Personal Finance account is required.

## Campos

| Campo | Valor |
|---|---|
| Categoria | Finance (Finanças). Só uma; não usar categorias de pagamento. |
| Endereço do servidor | `<MCP_URL>` |
| Autenticação | OAuth 2.1 com registro dinâmico de cliente (DCR) e PKCE; sem client secret |
| Documentação | `<WEB_APP_URL>/conecte-sua-ia` |
| Política de privacidade | `<WEB_APP_URL>/privacidade` |
| Suporte | `<WEB_APP_URL>/suporte` (e o e-mail de suporte do owner, se o formulário pedir e-mail) |
| Ícone | `<WEB_APP_URL>/icon.png` (PNG) |
| Pré-requisito para o usuário | Ter uma conta no Personal Finance (login do app) |
| Acesso a dados | Lê e registra dados do próprio usuário; registrar exige escopo `finance:write` e confirmação |
| Idiomas | Português (Brasil); a IA responde no idioma do usuário |

## Casos de uso (para o formulário)

1. Lançar um gasto do dia a dia conversando, com prévia e confirmação.
2. Registrar uma compra parcelada no cartão e ver em quais faturas as parcelas caem.
3. Saber quanto gastou no mês por categoria e comparar com o planejado.
4. Conferir a fatura aberta do cartão e o limite disponível.
5. Corrigir o valor ou a categoria de uma movimentação registrada errada.
