@import @invoice @concurrency
Feature: Simultaneous invoice imports
  Confirming the same invoice several times at once has the effect of confirming it once, and
  nothing done on the card meanwhile is lost.

  Background:
    Given today is "2026-08-05"
    And a wallet "Checking" with balance 3000.00
    And an expense category "Electronics"
    And a credit card "Inter" with limit 10000.00, closing day 3 and due day 10, paid from wallet "Checking"

  Scenario: Five simultaneous confirms of the same invoice import it once
    Given I extract an invoice for card "Inter" read as:
      | date       | description                           | amount  | installment |
      | 2026-07-05 | UBER *TRIP HELP.U                     | -18.90  |             |
      | 2026-07-06 | MERCADO PIRATININGA                   | -187.36 |             |
      | 2026-07-07 | NETFLIX ENTRETENIMENTO                | -59.90  |             |
      | 2026-07-08 | DL*GOOGLE YouTube                     | -24.90  |             |
      | 2026-07-09 | SHOPEE *UTILIDADES (Parcela 01 de 03) | -83.65  | 1/3         |
      | 2026-07-10 | PAGUE MENOS 1234                      | -45.00  |             |
      | 2026-07-11 | PAGSEGURO *LOJA                       | -30.00  |             |
    When I confirm the import 5 times at the same time
    Then the invoice of card "Inter" due in "2026-08" contains:
      | description                           | amount  | installment |
      | UBER *TRIP HELP.U                     | -18.90  |             |
      | MERCADO PIRATININGA                   | -187.36 |             |
      | NETFLIX ENTRETENIMENTO                | -59.90  |             |
      | DL*GOOGLE YouTube                     | -24.90  |             |
      | SHOPEE *UTILIDADES (Parcela 01 de 03) | -83.65  | 1/3         |
      | PAGUE MENOS 1234                      | -45.00  |             |
      | PAGSEGURO *LOJA                       | -30.00  |             |
    And the invoice of card "Inter" due in "2026-08" has amount -449.71
    And the invoice of card "Inter" due in "2026-09" has amount -83.65
    And the invoice of card "Inter" due in "2026-10" has amount -83.65
    And the available limit of card "Inter" is 9382.99
    And together the confirms created 9
    And together the confirms found 36 already imported

  Scenario: Purchases made while the invoice is being imported are not lost
    Given a credit card purchase "Shoes" of 50.00 on "2026-07-04" on card "Inter" under category "Electronics"
    And I extract an invoice for card "Inter" read as:
      | date       | description            | amount  |
      | 2026-07-05 | UBER *TRIP HELP.U      | -18.90  |
      | 2026-07-06 | MERCADO PIRATININGA    | -187.36 |
      | 2026-07-07 | NETFLIX ENTRETENIMENTO | -59.90  |
      | 2026-07-08 | DL*GOOGLE YouTube      | -24.90  |
    When I confirm the import while these purchases are made on card "Inter" under category "Electronics" at the same time:
      | date       | description | amount |
      | 2026-07-20 | Keyboard    | -10.00 |
      | 2026-07-21 | Mouse       | -20.00 |
      | 2026-07-22 | Monitor     | -30.00 |
      | 2026-07-23 | Headset     | -40.00 |
      | 2026-07-24 | Webcam      | -60.00 |
    Then the import created 4 and skipped 0
    And the invoice of card "Inter" due in "2026-08" contains:
      | description            | amount  | installment |
      | Shoes                  | -50.00  |             |
      | UBER *TRIP HELP.U      | -18.90  |             |
      | MERCADO PIRATININGA    | -187.36 |             |
      | NETFLIX ENTRETENIMENTO | -59.90  |             |
      | DL*GOOGLE YouTube      | -24.90  |             |
      | Keyboard               | -10.00  |             |
      | Mouse                  | -20.00  |             |
      | Monitor                | -30.00  |             |
      | Headset                | -40.00  |             |
      | Webcam                 | -60.00  |             |
    And the invoice of card "Inter" due in "2026-08" has amount -501.06
    And the available limit of card "Inter" is 9498.94
