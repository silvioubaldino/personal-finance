@import @invoice @credit-limit
Feature: Credit limit and wallet balance do not stop an import
  An issued invoice and a bank statement record what already happened: they are imported and the
  app warns when the available limit ends negative. A new purchase above the limit keeps being
  refused; the wallet balance never refuses anything.

  Background:
    Given today is "2026-08-05"
    And a wallet "Checking" with balance 100.00
    And an expense category "Electronics"
    And a credit card "Small" with limit 100.00, closing day 3 and due day 10, paid from wallet "Checking"

  Scenario: An invoice larger than the limit is imported with a warning
    When I import an invoice into card "Small" read as:
      | date       | description         | amount  |
      | 2026-07-12 | MERCADO PIRATININGA | -390.30 |
      | 2026-07-15 | NETFLIX             | -59.90  |
    Then the import created 2 and skipped 0
    And every item of the document is in the app
    And the invoice of card "Small" due in "2026-08" has amount -450.20
    And the available limit of card "Small" is -350.20
    And the import warns that the available limit is -350.20

  Scenario: Sending the same invoice again brings no warning
    When I import an invoice into card "Small" read as:
      | date       | description         | amount  |
      | 2026-07-12 | MERCADO PIRATININGA | -450.20 |
    And I confirm the import
    Then the import created 0 and skipped 1
    And the import has no warnings
    And the available limit of card "Small" is -350.20

  Scenario: An installment series larger than the limit is created entirely
    When I import an invoice into card "Small" read as:
      | date       | description                    | amount | installment |
      | 2026-07-09 | LOJA CENTRAL (Parcela 01 de 12) | -50.00 | 1/12        |
    Then the import created 12 and skipped 0
    And the available limit of card "Small" is -500.00
    And the import warns that the available limit is -500.00

  Scenario: Linking an installment with a higher amount takes the limit below zero
    Given a credit card purchase "Phone" in 2 installments of 45.00 starting "2026-07-10" on card "Small" under category "Electronics"
    When I extract an invoice into card "Small" read as:
      | date       | description              | amount | installment |
      | 2026-07-10 | PHONE (Parcela 01 de 02) | -60.00 | 1/2         |
    And I link "PHONE (Parcela 01 de 02)" to the purchase "Phone"
    And I confirm the import
    Then the available limit of card "Small" is -5.00
    And the import warns that the available limit is -5.00

  Scenario: A manual purchase above the limit is still refused
    When I make a credit card purchase "TV" of 150.00 on "2026-07-12" on card "Small" under category "Electronics"
    Then the operation is rejected as "insufficient limit"
    And the available limit of card "Small" is 100.00

  Scenario: A credit is accepted while the limit stays negative
    Given I import an invoice into card "Small" read as:
      | date       | description         | amount  |
      | 2026-07-12 | MERCADO PIRATININGA | -600.00 |
    When I register a credit "Refund" of 100.00 on "2026-07-20" on card "Small" under category "Electronics"
    Then the operation succeeds
    And the available limit of card "Small" is -400.00

  Scenario: A settlement on the statement is registered without wallet balance
    Given a credit card "Inter" with limit 1000.00, closing day 3 and due day 10, paid from wallet "Checking"
    And a credit card purchase "Sofa" of 300.00 on "2026-07-10" on card "Inter" under category "Electronics"
    When I extract a statement into wallet "Checking" read as:
      | date       | description         | amount  |
      | 2026-08-04 | DEBITO AUTOMATICO 1 | -300.00 |
    And I mark the line "DEBITO AUTOMATICO 1" as the settlement of the invoice of card "Inter" due in "2026-08"
    And I confirm the import
    Then the import registered 1 invoice payment without errors
    And the invoice of card "Inter" due in "2026-08" is paid
    And the balance of wallet "Checking" is -200.00

  Scenario: An advance payment on the statement is registered without wallet balance
    Given a credit card "Inter" with limit 1000.00, closing day 3 and due day 10, paid from wallet "Checking"
    And a credit card purchase "Sofa" of 300.00 on "2026-07-10" on card "Inter" under category "Electronics"
    When I extract a statement into wallet "Checking" read as:
      | date       | description         | amount  |
      | 2026-08-04 | DEBITO AUTOMATICO 1 | -150.00 |
    And I mark the line "DEBITO AUTOMATICO 1" as the advance payment of the invoice of card "Inter" due in "2026-08"
    And I confirm the import
    Then the import registered 1 invoice payment without errors
    And the invoice of card "Inter" due in "2026-08" is open
    And the available limit of card "Inter" is 850.00
    And the balance of wallet "Checking" is -50.00

  Scenario: Paying through the button without wallet balance leaves the wallet negative
    Given a credit card "Inter" with limit 1000.00, closing day 3 and due day 10, paid from wallet "Checking"
    And a credit card purchase "Sofa" of 300.00 on "2026-07-10" on card "Inter" under category "Electronics"
    When I pay the invoice of card "Inter" due in "2026-08" from wallet "Checking"
    Then the operation succeeds
    And the balance of wallet "Checking" is -200.00
