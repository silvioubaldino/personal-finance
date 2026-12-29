@wallet @money
Feature: Money is kept in integer cents
  Amounts are summed in cents. Every money field is answered in reais and in cents,
  and clients may send either one.

  Background:
    Given today is "2026-01-15"
    And an expense category "Home"
    And an income category "Salary"

  Scenario: A thousand small payments add up without residue
    Given a wallet "Checking" with balance 0.00
    When I post 1000 paid movements to wallet "Checking" under category "Salary" with {"amount": 0.10}
    Then the operation succeeds
    And wallet "Checking" reports balance 100 and balance_cents 10000

  Scenario: A client may send only the amount in cents
    Given a wallet "Checking" with balance 100.00
    When I post 1 paid movement to wallet "Checking" under category "Home" with {"amount_cents": -4590}
    Then the operation succeeds
    And the response reports "amount" as -45.9
    And the response reports "amount_cents" as -4590
    And wallet "Checking" reports balance 54.1 and balance_cents 5410

  Scenario: Conflicting amounts are rejected and nothing is written
    Given a wallet "Checking" with balance 100.00
    When I post 1 paid movement to wallet "Checking" under category "Salary" with {"amount": 10, "amount_cents": 1001}
    Then the operation is rejected as "invalid input"
    And wallet "Checking" has 0 movements stored
    And wallet "Checking" reports balance 100 and balance_cents 10000

  Scenario: A fraction of a cent is rejected
    Given a wallet "Checking" with balance 100.00
    When I post 1 paid movement to wallet "Checking" under category "Salary" with {"amount_cents": 10.5}
    Then the operation is rejected as "invalid input"
    And wallet "Checking" has 0 movements stored

  Scenario: An old client sending only reais gets the same answer as before plus the pair
    Given a wallet "Checking" with balance 100.00
    When I post 1 paid movement to wallet "Checking" under category "Home" with {"amount": -45.9}
    Then the operation succeeds
    And the response reports "amount" as -45.9
    And the response reports "amount_cents" as -4590
    And wallet "Checking" reports balance 54.1 and balance_cents 5410
