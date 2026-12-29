@estimate
Feature: Estimates of a month
  A category has a single estimate per month, never smaller than its subcategories require.

  Background:
    Given today is "2026-01-15"
    And an expense category "Home"
    And a subcategory "Rent" of "Home"
    And a subcategory "Power" of "Home"

  Scenario: A category already planned in the month is not planned again
    Given an estimate of 500.00 for category "Home" in "2026-03"
    When I add an estimate of 900.00 for category "Home" in "2026-03"
    Then the operation is rejected as "conflict"
    And the estimate of category "Home" in "2026-03" is -500.00

  Scenario: The same category can be planned in another month
    Given an estimate of 500.00 for category "Home" in "2026-03"
    When I add an estimate of 900.00 for category "Home" in "2026-04"
    Then the operation succeeds
    And the estimate of category "Home" in "2026-04" is -900.00

  Scenario: A subcategory already planned in the month is not planned again
    Given an estimate of 500.00 for category "Home" in "2026-03"
    And an estimate of 200.00 for subcategory "Rent" in "2026-03"
    When I add an estimate of 300.00 for subcategory "Rent" in "2026-03"
    Then the operation is rejected as "conflict"
    And the estimate of category "Home" in "2026-03" is -500.00

  Scenario: Subcategories that fit keep the category estimate
    Given an estimate of 500.00 for category "Home" in "2026-03"
    When I add an estimate of 200.00 for subcategory "Rent" in "2026-03"
    Then the operation succeeds
    And the estimate of category "Home" in "2026-03" is -500.00

  Scenario: Subcategories above the category estimate raise it
    Given an estimate of 500.00 for category "Home" in "2026-03"
    And an estimate of 400.00 for subcategory "Rent" in "2026-03"
    When I add an estimate of 250.00 for subcategory "Power" in "2026-03"
    Then the operation succeeds
    And the estimate of category "Home" in "2026-03" is -650.00

  Scenario: Raising a subcategory above the category estimate raises it
    Given an estimate of 500.00 for category "Home" in "2026-03"
    And an estimate of 400.00 for subcategory "Rent" in "2026-03"
    When I change the estimate of subcategory "Rent" in "2026-03" to 700.00
    Then the operation succeeds
    And the estimate of category "Home" in "2026-03" is -700.00
