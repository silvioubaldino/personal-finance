//go:build acceptance

package steps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/cucumber/godog"

	"personal-finance/test/acceptance/world"
)

func registerCentsSteps(sc *godog.ScenarioContext) {
	sc.Step(`^I post (\d+) paid movements? to wallet "([^"]*)" under category "([^"]*)" with (\{.*\})$`, postPaidMovements)
	sc.Step(`^the response reports "([^"]*)" as (-?\d+(?:\.\d+)?)$`, theResponseReports)
	sc.Step(`^wallet "([^"]*)" reports balance (-?\d+(?:\.\d+)?) and balance_cents (-?\d+)$`, walletReportsBothBalances)
	sc.Step(`^wallet "([^"]*)" has (\d+) movements stored$`, walletHasStoredMovements)
}

func postPaidMovements(ctx context.Context, count int, wallet, category, amountFields string) error {
	w := world.From(ctx)
	walletRef, ok := w.Wallets[wallet]
	if !ok {
		return fmt.Errorf("unknown wallet %q", wallet)
	}
	categoryRef, ok := w.Categories[category]
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}

	body := map[string]any{
		"description":  "Cents",
		"date":         apiDate(w.Now),
		"wallet_id":    walletRef.ID,
		"category_id":  categoryRef.ID,
		"type_payment": defaultTypePayment,
		"is_paid":      true,
	}
	var amounts map[string]json.RawMessage
	if err := json.Unmarshal([]byte(amountFields), &amounts); err != nil {
		return fmt.Errorf("invalid amount fields %q: %w", amountFields, err)
	}
	for field, value := range amounts {
		body[field] = value
	}

	for range count {
		resp, err := w.Act(http.MethodPost, "/v2/movements/", body)
		if err != nil || !resp.OK() {
			return err
		}
	}
	return nil
}

func theResponseReports(ctx context.Context, field, expected string) error {
	w := world.From(ctx)
	if w.Last() == nil {
		return fmt.Errorf("no operation has been performed yet")
	}
	return reportsField(w.Last().Body, field, expected)
}

func walletReportsBothBalances(ctx context.Context, name, balance, cents string) error {
	w := world.From(ctx)
	ref, ok := w.Wallets[name]
	if !ok {
		return fmt.Errorf("unknown wallet %q", name)
	}
	resp, err := w.Query(http.MethodGet, "/v2/wallets/"+ref.ID.String())
	if err != nil {
		return err
	}
	if err := reportsField(resp.Body, "balance", balance); err != nil {
		return err
	}
	return reportsField(resp.Body, "balance_cents", cents)
}

func reportsField(body []byte, field, expected string) error {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(body, &document); err != nil {
		return fmt.Errorf("decoding %s: %w", body, err)
	}
	if got := string(document[field]); got != expected {
		return fmt.Errorf("expected %q to be %s, got %q in %s", field, expected, got, body)
	}
	return nil
}

func walletHasStoredMovements(ctx context.Context, name, count string) error {
	w := world.From(ctx)
	ref, ok := w.Wallets[name]
	if !ok {
		return fmt.Errorf("unknown wallet %q", name)
	}
	want, err := strconv.ParseInt(count, 10, 64)
	if err != nil {
		return err
	}
	var got int64
	if err := w.DB().Raw(`SELECT COUNT(*) FROM movements WHERE wallet_id = ? AND user_id = ?`, ref.ID, w.UserID).Scan(&got).Error; err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("wallet %q: expected %d movements, found %d", name, want, got)
	}
	return nil
}
