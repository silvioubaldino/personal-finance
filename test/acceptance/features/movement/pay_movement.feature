@movement @paid
Feature: Pay and revert the payment of a movement
  Paying moves the money in the wallet; reverting gives it back.

  Background:
    Given today is "2026-03-10"
    And a wallet "Checking" with balance 1000.00
    And an expense category "Home"
    And a pending expense "Rent" of 400.00 on "2026-03-05" in wallet "Checking" under category "Home"

  Scenario: Paying a pending expense debits the wallet
    When I pay "Rent"
    Then the operation succeeds
    And "Rent" is paid
    And the balance of wallet "Checking" is 600.00

  Scenario: Paying a movement that is already paid is rejected
    Given I paid "Rent"
    When I pay "Rent"
    Then the operation is rejected as "conflict"
    And the balance of wallet "Checking" is 600.00

  Scenario: Reverting a payment gives the money back
    Given I paid "Rent"
    When I revert the payment of "Rent"
    Then the operation succeeds
    And "Rent" is pending
    And the balance of wallet "Checking" is 1000.00

  Scenario: Reverting a movement that is pending is rejected
    When I revert the payment of "Rent"
    Then the operation is rejected as "conflict"
    And the balance of wallet "Checking" is 1000.00

  Scenario: Paying an expense above the wallet balance leaves the wallet negative
    Given an expense category "Car"
    And a pending expense "Car" of 1500.00 on "2026-03-06" in wallet "Checking" under category "Car"
    When I pay "Car"
    Then the operation succeeds
    And "Car" is paid
    And the balance of wallet "Checking" is -500.00

  Scenario: Reverting an income already spent leaves the wallet negative
    Given an income category "Salary"
    And a paid income "Bonus" of 500.00 on "2026-03-06" in wallet "Checking" under category "Salary"
    And an expense category "Trip"
    And a paid expense "Trip" of 1200.00 on "2026-03-07" in wallet "Checking" under category "Trip"
    When I revert the payment of "Bonus"
    Then the operation succeeds
    And the balance of wallet "Checking" is -200.00
