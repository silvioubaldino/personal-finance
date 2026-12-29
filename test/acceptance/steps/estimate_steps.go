//go:build acceptance

package steps

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/cucumber/godog"
	"github.com/google/uuid"

	"personal-finance/test/acceptance/world"
)

type subEstimateView struct {
	ID            uuid.UUID `json:"id"`
	SubCategoryID uuid.UUID `json:"sub_category_id"`
	Amount        float64   `json:"amount"`
}

type estimateView struct {
	ID            uuid.UUID         `json:"id"`
	CategoryID    uuid.UUID         `json:"category_id"`
	Amount        float64           `json:"amount"`
	SubCategories []subEstimateView `json:"estimates_sub_categories"`
}

func registerEstimateSteps(sc *godog.ScenarioContext) {
	sc.Step(`^(?:I add )?an estimate of `+amountRe+` for category "([^"]*)" in "(\d{4}-\d{2})"$`, addEstimate)
	sc.Step(`^(?:I add )?an estimate of `+amountRe+` for subcategory "([^"]*)" in "(\d{4}-\d{2})"$`, addSubEstimate)
	sc.Step(`^I change the estimate of subcategory "([^"]*)" in "(\d{4}-\d{2})" to `+amountRe+`$`, changeSubEstimate)
	sc.Step(`^the estimate of category "([^"]*)" in "(\d{4}-\d{2})" is (-?\d+(?:\.\d+)?)$`, estimateIs)
}

func addEstimate(ctx context.Context, rawAmount, category, rawMonth string) error {
	w := world.From(ctx)
	ref, ok := w.Categories[category]
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}
	amount, month, err := amountAndMonth(rawAmount, rawMonth)
	if err != nil {
		return err
	}

	_, err = w.Act(http.MethodPost, "/v2/estimate/", map[string]any{
		"category_id": ref.ID, "month": int(month.Month()), "year": month.Year(), "amount": amount,
	})
	return err
}

func addSubEstimate(ctx context.Context, rawAmount, subcategory, rawMonth string) error {
	w := world.From(ctx)
	ref, ok := w.SubCats[subcategory]
	if !ok {
		return fmt.Errorf("unknown subcategory %q", subcategory)
	}
	amount, month, err := amountAndMonth(rawAmount, rawMonth)
	if err != nil {
		return err
	}
	parent, err := estimateOf(w, ref.CategoryID, month)
	if err != nil {
		return err
	}

	_, err = w.Act(http.MethodPost, "/v2/sub-estimate/", map[string]any{
		"sub_category_id": ref.ID, "estimate_category_id": parent.ID,
		"month": int(month.Month()), "year": month.Year(), "amount": amount,
	})
	return err
}

func changeSubEstimate(ctx context.Context, subcategory, rawMonth, rawAmount string) error {
	w := world.From(ctx)
	ref, ok := w.SubCats[subcategory]
	if !ok {
		return fmt.Errorf("unknown subcategory %q", subcategory)
	}
	amount, month, err := amountAndMonth(rawAmount, rawMonth)
	if err != nil {
		return err
	}
	parent, err := estimateOf(w, ref.CategoryID, month)
	if err != nil {
		return err
	}
	for _, sub := range parent.SubCategories {
		if sub.SubCategoryID == ref.ID {
			_, err := w.Act(http.MethodPut, "/v2/sub-estimate/"+sub.ID.String(), map[string]any{"amount": amount})
			return err
		}
	}
	return fmt.Errorf("subcategory %q has no estimate in %s", subcategory, rawMonth)
}

func estimateIs(ctx context.Context, category, rawMonth, rawAmount string) error {
	w := world.From(ctx)
	ref, ok := w.Categories[category]
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}
	expected, month, err := amountAndMonth(rawAmount, rawMonth)
	if err != nil {
		return err
	}
	estimate, err := estimateOf(w, ref.ID, month)
	if err != nil {
		return err
	}
	if world.Cents(estimate.Amount) != world.Cents(expected) {
		return fmt.Errorf("estimate of %q in %s: expected %.2f, got %.2f", category, rawMonth, expected, estimate.Amount)
	}
	return nil
}

func amountAndMonth(rawAmount, rawMonth string) (float64, time.Time, error) {
	amount, err := money(rawAmount)
	if err != nil {
		return 0, time.Time{}, err
	}
	month, err := time.Parse("2006-01", rawMonth)
	return amount, month, err
}

func estimateOf(w *world.World, categoryID uuid.UUID, month time.Time) (estimateView, error) {
	query := url.Values{"month": {strconv.Itoa(int(month.Month()))}, "year": {strconv.Itoa(month.Year())}}
	resp, err := w.Query(http.MethodGet, "/v2/estimate/?"+query.Encode())
	if err != nil {
		return estimateView{}, err
	}
	var estimates []estimateView
	if err := resp.Decode(&estimates); err != nil {
		return estimateView{}, err
	}

	var found []estimateView
	for _, estimate := range estimates {
		if estimate.CategoryID == categoryID {
			found = append(found, estimate)
		}
	}
	if len(found) != 1 {
		return estimateView{}, fmt.Errorf("expected one estimate for the category in %s, got %d", month.Format("2006-01"), len(found))
	}
	return found[0], nil
}
