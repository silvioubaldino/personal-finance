@import @statement @idempotency
Feature: Reimporting a statement
  Importing the same lines again — the same file or an overlapping one — never duplicates them.

  Background:
    Given today is "2026-09-01"
    And a wallet "Checking" with balance 3000.00
    And an income category "Salary"
    And an expense category "Utilities"
    And an expense category "Food"

  Scenario: Reimporting the same statement creates nothing
    Given I import a statement into wallet "Checking" read as:
      | date       | description                    | amount  |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA | 6500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL  | -23.80  |
    When I import a statement into wallet "Checking" read as:
      | date       | description                    | amount  |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA | 6500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL  | -23.80  |
    Then the import created 0 and skipped 2
    And the balance of wallet "Checking" is 9476.20

  Scenario: Overlapping statements do not duplicate the shared lines
    Given I import the statement "extrato-2026-08" into wallet "Checking"
    When I import the statement "extrato-2026-08-segunda-quinzena" into wallet "Checking"
    Then the import created 2 and skipped 7
    And every item of the document is in the app

  Scenario: Reimporting reports the lines that were already imported
    Given I import a statement into wallet "Checking" read as:
      | date       | description                    | amount  |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA | 6500.00 |
    When I import a statement into wallet "Checking" read as:
      | date       | description                    | amount  |
      | 2026-08-01 | PIX RECEBIDO SALARIO ACME LTDA | 6500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL  | -23.80  |
    Then the import created 1 and skipped 1
    And the import found 1 already imported

  Scenario: Resending a statement with an invoice payment line registers nothing twice
    Given a credit card "Inter" with limit 10000.00, closing day 3 and due day 10, paid from wallet "Checking"
    And a credit card purchase "NOTEBOOK" of 500.00 on "2026-07-20" on card "Inter" under category "Food"
    And I extract a statement for wallet "Checking" read as:
      | date       | description                   | amount  |
      | 2026-08-10 | PAGAMENTO DE FATURA INTER     | -500.00 |
      | 2026-08-12 | COMPRA DEBITO PADARIA CENTRAL | -23.80  |
      | 2026-08-15 | COMPRA DEBITO MERCADO         | -150.00 |
    And I mark the line "PAGAMENTO DE FATURA INTER" as the payment of the invoice of card "Inter" due in "2026-08"
    And I confirm the import
    And the import registered 1 invoice payment
    When I confirm the import
    Then the import created 0 and skipped 3
    And the import registered 0 invoice payments
    And the balance of wallet "Checking" is 2326.20
    And the available limit of card "Inter" is 10000.00
    And the import found 3 already imported
