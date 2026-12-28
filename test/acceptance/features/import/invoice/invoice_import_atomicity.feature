@import @invoice @atomicity
Feature: An invoice import is saved entirely or not at all

  Background:
    Given today is "2026-08-05"
    And a wallet "Checking" with balance 3000.00
    And an expense category "Electronics"
    And a credit card "Inter" with limit 10000.00, closing day 3 and due day 10, paid from wallet "Checking"

  Scenario: A failure in the middle of the write saves nothing and resending imports everything
    Given I extract an invoice for card "Inter" read as:
      | date       | description                           | amount  | installment |
      | 2026-07-09 | SHOPEE *UTILIDADES (Parcela 01 de 03) | -83.65  | 1/3         |
      | 2026-07-12 | MERCADO PIRATININGA                   | -187.36 |             |
      | 2026-07-15 | NETFLIX ENTRETENIMENTO                | -59.90  |             |
      | 2026-07-19 | MP *CONECTCAR                         | -4.37   |             |
    And the database fails when saving "NETFLIX ENTRETENIMENTO"
    When I confirm the import
    Then the operation fails unexpectedly
    And nothing of the document was saved
    And the invoice of card "Inter" due in "2026-08" does not exist
    And the invoice of card "Inter" due in "2026-09" does not exist
    And the invoice of card "Inter" due in "2026-10" does not exist
    And the available limit of card "Inter" is 10000.00
    When the database recovers
    And I confirm the import
    Then the import created 6 and skipped 0
    And the invoice of card "Inter" due in "2026-08" has amount -335.28
    And the invoice of card "Inter" due in "2026-09" has amount -83.65
    And the invoice of card "Inter" due in "2026-10" has amount -83.65
    And the available limit of card "Inter" is 9497.42
