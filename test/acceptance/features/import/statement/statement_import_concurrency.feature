@import @statement @concurrency
Feature: Simultaneous statement imports
  Confirming the same statement twice at once has the effect of confirming it once.

  Background:
    Given today is "2026-09-01"
    And a wallet "Checking" with balance 3000.00
    And an expense category "Electronics"
    And a credit card "Inter" with limit 10000.00, closing day 3 and due day 10, paid from wallet "Checking"

  Scenario: Two simultaneous confirms of the same statement import it once
    Given I extract a statement for wallet "Checking" read as:
      | date       | description                          | amount   |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA       | 6500.00  |
      | 2026-08-02 | PAGAMENTO BOLETO ALUGUEL IMOBILIARIA | -2100.00 |
      | 2026-08-05 | COMPRA DEBITO MERCADO                | -150.00  |
      | 2026-08-08 | CONTA DE LUZ ENEL                    | -187.42  |
      | 2026-08-10 | CONTA DE AGUA                        | -80.00   |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL        | -23.80   |
    When I confirm the import 2 times at the same time
    Then the movements of wallet "Checking" in "2026-08" are:
      | description                          | amount   | paid |
      | PIX RECEBIDO SALARIO ACME LTDA       | 6500.00  | yes  |
      | PAGAMENTO BOLETO ALUGUEL IMOBILIARIA | -2100.00 | yes  |
      | COMPRA DEBITO MERCADO                | -150.00  | yes  |
      | CONTA DE LUZ ENEL                    | -187.42  | yes  |
      | CONTA DE AGUA                        | -80.00   | yes  |
      | COMPRA DEBITO PADARIA CENTRAL        | -23.80   | yes  |
    And the balance of wallet "Checking" is 6958.78
    And together the confirms created 6
    And together the confirms found 6 already imported

  Scenario: Two simultaneous confirms pay the invoice of a statement line once
    Given a credit card purchase "NOTEBOOK" of 500.00 on "2026-07-20" on card "Inter" under category "Electronics"
    And I extract a statement for wallet "Checking" read as:
      | date       | description                   | amount  |
      | 2026-08-10 | PAGAMENTO DE FATURA INTER     | -500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL | -23.80  |
    And I mark the line "PAGAMENTO DE FATURA INTER" as the payment of the invoice of card "Inter" due in "2026-08"
    When I confirm the import 2 times at the same time
    Then the balance of wallet "Checking" is 2476.20
    And the invoice of card "Inter" due in "2026-08" is paid
    And the available limit of card "Inter" is 10000.00
    And together the confirms created 1
    And together the confirms found 2 already imported
