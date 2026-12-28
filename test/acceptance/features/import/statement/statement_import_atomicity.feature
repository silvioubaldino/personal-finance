@import @statement @atomicity
Feature: A statement import is saved entirely or not at all

  Background:
    Given today is "2026-09-01"
    And a wallet "Checking" with balance 3000.00
    And an expense category "Electronics"
    And a credit card "Inter" with limit 10000.00, closing day 3 and due day 10, paid from wallet "Checking"

  Scenario: A failure in the middle of the write saves nothing and resending imports everything
    Given I extract a statement for wallet "Checking" read as:
      | date       | description                    | amount  |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA | 6500.00 |
      | 2026-08-05 | COMPRA DEBITO MERCADO          | -150.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL  | -23.80  |
    And the database fails when saving "COMPRA DEBITO MERCADO"
    When I confirm the import
    Then the operation fails unexpectedly
    And nothing of the document was saved
    And the balance of wallet "Checking" is 3000.00
    When the database recovers
    And I confirm the import
    Then the import created 3 and skipped 0
    And the balance of wallet "Checking" is 9326.20

  Scenario: A failure after an invoice payment line also undoes the payment
    Given a credit card purchase "NOTEBOOK" of 500.00 on "2026-07-20" on card "Inter" under category "Electronics"
    And I extract a statement for wallet "Checking" read as:
      | date       | description                   | amount  |
      | 2026-08-10 | PAGAMENTO DE FATURA INTER     | -500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL | -23.80  |
    And I mark the line "PAGAMENTO DE FATURA INTER" as the payment of the invoice of card "Inter" due in "2026-08"
    And the database fails when saving "COMPRA DEBITO PADARIA CENTRAL"
    When I confirm the import
    Then the operation fails unexpectedly
    And the invoice of card "Inter" due in "2026-08" is open
    And the balance of wallet "Checking" is 3000.00
    And the available limit of card "Inter" is 9500.00
