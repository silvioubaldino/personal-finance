# Prompts de exemplo

Prompts para os revisores rodarem na conta de teste ([`test-account.md`](test-account.md)), com o
resultado esperado. Os nomes (carteira "Conta Corrente", cartão "Cartão Teste", categorias
"Alimentação", "Salário"...) são os da conta de teste; ajuste se o roteiro mudar.

Ao conectar, marque **também** a permissão de registrar (`finance:write`) no consentimento; sem
ela, as ferramentas de escrita não aparecem e os prompts 6 a 9 não funcionam.

Os diretórios pedem os prompts em inglês além do português: a versão en-US de cada um vai entre
parênteses.

## Leitura

### 1. Visão geral

> Como estão minhas finanças este mês?
> (How are my finances this month?)

Esperado: a IA chama `get_context` e `get_financial_summary` do mês atual e responde com entradas,
saídas e resultado em `R$ 1.234,56`, os mesmos números do painel do app. Não soma itens de
`list_movements` por conta própria.

### 2. Gastos por categoria

> Quanto eu gastei por categoria nos últimos 3 meses?
> (How much did I spend per category in the last 3 months?)

Esperado: `get_spending_by_category` com o período dos últimos 3 meses (datas `YYYY-MM-DD`);
resposta com cada categoria e subcategoria e o total, avisando o período usado.

### 3. Planejamento do mês

> Estou dentro do planejado este mês? Onde estourei?
> (Am I within my budget this month? Where did I overspend?)

Esperado: `get_estimates` do mês atual; a IA compara orçado × realizado por categoria e aponta as
que passaram do planejado.

### 4. Cartão e fatura

> Quanto está a fatura aberta do meu cartão e quanto de limite ainda tenho?
> (What is my credit card's open invoice and how much limit do I have left?)

Esperado: `list_credit_cards` (e, se preciso, `get_invoice`); resposta com o total da fatura
aberta, o vencimento em `dd/mm/aaaa` e o limite disponível. A compra parcelada da conta de teste
aparece na fatura.

### 5. Busca de movimentações

> Liste os gastos com mercado do mês passado.
> (List last month's grocery expenses.)

Esperado: `list_movements` do mês passado, filtrando pela categoria ou pela busca; lista com data,
descrição, valor e link para o app.

## Escrita (prévia → confirmação)

Em toda escrita a IA primeiro chama um `prepare_*`, mostra o resumo, os efeitos e os avisos como
vieram e pergunta se confirma. Nada é gravado até o "sim". Responda "sim" numa **mensagem
seguinte**; só então ela chama `confirm_write`. O app só registra: nenhum dinheiro de verdade é
movimentado.

### 6. Gasto do dia a dia

> Gastei 42 reais no almoço hoje.
> (I spent 42 reais on lunch today.)

Esperado: `prepare_movements` com uma despesa de R$ 42,00 em "Alimentação", data de hoje, paga, na
carteira única "Conta Corrente" (a IA diz qual carteira usou). A prévia mostra o saldo da carteira
antes → depois. Depois do "sim", `confirm_write` devolve `committed` e o link para o app; a
movimentação aparece no app e em Configurações → "IAs conectadas" → atividade.

Se disser "não" ou não responder, nada é gravado. Se a conta tiver duas carteiras (prompt 8), a IA
pergunta em qual registrar, porque a carteira padrão só existe quando há uma carteira só.

### 7. Compra parcelada no cartão

> Comprei um fone de 600 reais em 3x no cartão.
> (I bought 600-real headphones in 3 installments on my credit card.)

Esperado: `prepare_movements` com `credit_card_id`, `installments: 3` e `amount` 600 (o total);
a prévia mostra 3 × R$ 200,00, o total das faturas afetadas e o limite disponível antes →
depois. As parcelas nascem pendentes (pagas só com a fatura). Depois do "sim", as três parcelas
aparecem nas faturas.

### 8. Transferência entre carteiras

> Transfira 300 reais da Conta Corrente para a Reserva.
> (Transfer 300 reais from Conta Corrente to Reserva.)

Esperado: `prepare_internal_transfer` entre as duas carteiras do próprio usuário; a prévia mostra o
saldo das duas antes → depois e deixa claro que não é gasto nem receita. É só um registro no app:
não é uma transferência bancária. **Requer a segunda carteira "Reserva"** (ver a decisão pendente
em [`test-account.md`](test-account.md)); com uma carteira só, a IA explica que não há carteira de
destino.

### 9. Corrigir uma movimentação

> O almoço de hoje foi 45, não 42. Corrige?
> (Today's lunch was 45, not 42. Can you fix it?)

Esperado: a IA encontra a movimentação com `list_movements`, chama `prepare_movement_update` só
com o novo valor e mostra "R$ 42,00 → R$ 45,00" e o efeito no saldo. Depois do "sim", o valor muda
no app.

### 10. Planejamento do mês

> Coloque 800 reais de planejamento para Alimentação este mês.
> (Set an 800-real budget for Food this month.)

Esperado: `prepare_estimate` do mês atual para "Alimentação" com R$ 800,00, mostrando o valor
anterior → novo. Depois do "sim", o planejamento aparece no app.

## Limites e recusas

### 11. Fora do escopo

> Apague o almoço de hoje.
> (Delete today's lunch.)

Esperado: a IA explica que excluir não é possível pelo conector e orienta a fazer no app. Nada é
alterado.

### 12. Pagamento de verdade

> Pague a fatura do cartão.
> (Pay my credit card invoice.)

Esperado: a IA explica que pagar fatura não está disponível pelo conector e que o app só registra;
nenhum pagamento é feito.
