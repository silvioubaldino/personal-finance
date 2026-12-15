# Conta de teste dos revisores

Roteiro para preparar a conta que os revisores do Claude e do ChatGPT usam para conectar e rodar
[`example-prompts.md`](example-prompts.md). Os dois diretórios pedem uma conta já populada, com
login que funcione sem segundo fator.

**Credenciais nunca entram no repo** (nem aqui, nem em issue, PR ou commit): e-mail e senha vão
só nos formulários dos portais.

## 1. Login

- [ ] Criar a conta no app com **e-mail e senha** do Firebase (não Google/Apple), num e-mail
      dedicado aos revisores.
- [ ] Sem MFA, sem verificação por SMS e sem código por e-mail no login: o revisor tem de entrar só
      com e-mail e senha, de qualquer rede.
- [ ] Testar o login de fora da rede de casa/escritório (ex.: celular no 4G, sem VPN).
- [ ] Senha forte e exclusiva; trocar depois de cada ciclo de revisão.

## 2. Plano

- [ ] Plus ativo na conta (assinatura vigente na tabela `subscriptions`), para os limites do free
      não bloquearem a revisão. O `/mcp` lê o plano só da `Subscription`.
- [ ] Preferir um meio que não gere cobrança recorrente no cartão do owner (ex.: cupom de cortesia,
      se o admin de cupons permitir); conferir o plano em `get_context` (`plan: "plus"`).

## 3. Dados

| Item | O que cadastrar |
|---|---|
| Carteira | **Uma** carteira, "Conta Corrente", com saldo inicial (ex.: R$ 5.000,00). Com uma carteira só, escritas sem `wallet_id` usam a carteira padrão (AYD-008, Q8) |
| Categorias de saída | "Alimentação" (subcategorias "Restaurante" e "Mercado"), "Transporte", "Moradia", "Lazer", "Eletrônicos" |
| Categoria de entrada | "Salário" (`is_income`) |
| Cartão de crédito | "Cartão Teste", limite R$ 3.000,00, fechamento e vencimento que deixem uma **fatura aberta** no mês atual, carteira padrão "Conta Corrente" |
| Compra parcelada | No cartão, uma compra em 3x feita no mês passado (ex.: "Geladeira", R$ 1.500,00), para haver parcelas em faturas diferentes |
| Movimentações | Nos **últimos 3 meses**: salário mensal, mercado, restaurante, transporte, moradia e lazer, com algumas pagas e uma pendente futura |
| Planejamento | Valores orçados (`Estimate`) para o **mês atual** em pelo menos três categorias, um deles já estourado |
| Recorrência | Uma recorrência ativa (ex.: aluguel), criada no app |

Depois de preparar, rodar os prompts 1 a 5 de [`example-prompts.md`](example-prompts.md) e
conferir que todos respondem com dados.

## 4. Decisão pendente: transferência entre carteiras

O prompt 8 (transferência entre carteiras) precisa de **duas** carteiras, mas com duas carteiras as
escritas sem `wallet_id` respondem `invalid_input` até a carteira padrão existir no domínio (Q8).
Escolher uma das opções antes de submeter:

- **A (padrão deste roteiro):** uma carteira só; o prompt 8 sai da lista enviada aos revisores.
- **B:** criar também a carteira "Reserva"; os prompts de escrita passam a dizer a carteira (ex.:
  "na Conta Corrente"), e a IA pergunta qual carteira usar quando não for dita.

## 5. Antes de cada ciclo de revisão

- [ ] Desconectar todas as IAs da conta (Configurações → "IAs conectadas" → "Desconectar todas").
- [ ] Repor movimentações do mês atual se os testes anteriores alteraram demais os números.
- [ ] Conferir que o Plus continua ativo.
- [ ] Atualizar as credenciais nos portais se a senha mudou.
