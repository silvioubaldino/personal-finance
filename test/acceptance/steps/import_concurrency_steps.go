//go:build acceptance

package steps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"personal-finance/internal/domain"
	"personal-finance/test/acceptance/world"
)

func registerImportConcurrencySteps(sc *godog.ScenarioContext) {
	sc.Step(`^I confirm the import (\d+) times at the same time$`, confirmAtOnce)
	sc.Step(`^I confirm the import while these purchases are made on card "([^"]*)" under category "([^"]*)" at the same time:$`, confirmWhilePurchasing)
	sc.Step(`^together the confirms created (\d+)$`, togetherTheConfirmsCreated)
	sc.Step(`^together the confirms found (\d+) already imported$`, togetherTheConfirmsFoundAlreadyImported)
	sc.Step(`^the import found (\d+) already imported$`, theImportFoundAlreadyImported)
	sc.Step(`^the import registered (\d+) invoice payments?$`, theImportRegisteredInvoicePayments)
	sc.Step(`^the import reports an error for "([^"]*)"$`, theImportReportsAnErrorFor)
	sc.Step(`^I mark the line "([^"]*)" as the payment of the invoice of card "([^"]*)" due in `+monthRe+`$`, markAsInvoicePayment)
	sc.Step(`^the database fails when saving "([^"]*)"$`, theDatabaseFailsWhenSaving)
	sc.Step(`^the database recovers$`, theDatabaseRecovers)
	sc.Step(`^the operation fails unexpectedly$`, theOperationFailsUnexpectedly)
	sc.Step(`^nothing of the document was saved$`, nothingOfTheDocumentWasSaved)
}

func confirmAtOnce(ctx context.Context, times string) error {
	w := world.From(ctx)
	if w.Import == nil {
		return errors.New("no import in progress")
	}
	n, _ := strconv.Atoi(times)
	requests := make([]world.Request, n)
	for i := range requests {
		requests[i] = confirmRequest(w.Import)
	}
	responses, err := w.ActAtOnce(requests)
	if err != nil {
		return err
	}
	w.Import.Concurrent = nil
	for _, resp := range responses {
		if !resp.OK() {
			continue
		}
		var result world.ConfirmResult
		if err := resp.Decode(&result); err != nil {
			return err
		}
		w.Import.Concurrent = append(w.Import.Concurrent, result)
	}
	return nil
}

func confirmWhilePurchasing(ctx context.Context, card, category string, table *godog.Table) error {
	w := world.From(ctx)
	if w.Import == nil {
		return errors.New("no import in progress")
	}
	cardRef, ok := w.Cards[card]
	if !ok {
		return fmt.Errorf("unknown credit card %q", card)
	}
	categoryRef, ok := w.Categories[category]
	if !ok {
		return fmt.Errorf("unknown category %q", category)
	}

	requests := []world.Request{confirmRequest(w.Import)}
	for _, row := range tableRows(table) {
		amount, err := money(row["amount"])
		if err != nil {
			return err
		}
		day, err := dateOf(row["date"])
		if err != nil {
			return err
		}
		requests = append(requests, world.Request{
			Method: http.MethodPost,
			Path:   "/v2/movements/",
			Body: map[string]any{
				"description":      row["description"],
				"amount":           amount,
				"date":             apiDate(day),
				"category_id":      categoryRef.ID,
				"type_payment":     "credit_card",
				"is_paid":          false,
				"credit_card_info": map[string]any{"credit_card_id": cardRef.ID},
			},
		})
	}

	responses, err := w.ActAtOnce(requests)
	if err != nil {
		return err
	}
	if !responses[0].OK() {
		return nil
	}
	var result world.ConfirmResult
	if err := responses[0].Decode(&result); err != nil {
		return err
	}
	w.Import.Result = &result
	return nil
}

func concurrentResults(ctx context.Context) ([]world.ConfirmResult, error) {
	w := world.From(ctx)
	if w.Import == nil || len(w.Import.Concurrent) == 0 {
		return nil, errors.New("no simultaneous confirms")
	}
	return w.Import.Concurrent, nil
}

func describeConfirms(results []world.ConfirmResult) string {
	var b strings.Builder
	for _, r := range results {
		fmt.Fprintf(&b, "\n  created=%d skipped=%d errors=%v", r.Created, r.Skipped, r.Errors)
	}
	return b.String()
}

func togetherTheConfirmsCreated(ctx context.Context, expected string) error {
	results, err := concurrentResults(ctx)
	if err != nil {
		return err
	}
	want, _ := strconv.Atoi(expected)
	var got int
	for _, r := range results {
		got += r.Created
	}
	if got != want {
		return fmt.Errorf("expected the confirms to create %d together, got %d:%s", want, got, describeConfirms(results))
	}
	return nil
}

func togetherTheConfirmsFoundAlreadyImported(ctx context.Context, expected string) error {
	results, err := concurrentResults(ctx)
	if err != nil {
		return err
	}
	want, _ := strconv.Atoi(expected)
	var got int
	for _, r := range results {
		if r.AlreadyImported == nil {
			return errors.New("the confirm response has no already_imported")
		}
		got += *r.AlreadyImported
	}
	if got != want {
		return fmt.Errorf("expected %d already imported together, got %d:%s", want, got, describeConfirms(results))
	}
	return nil
}

func confirmResult(ctx context.Context) (world.ConfirmResult, error) {
	w := world.From(ctx)
	if w.Import == nil || w.Import.Result == nil {
		return world.ConfirmResult{}, errors.New("no confirmed import")
	}
	return *w.Import.Result, nil
}

func theImportFoundAlreadyImported(ctx context.Context, expected string) error {
	r, err := confirmResult(ctx)
	if err != nil {
		return err
	}
	if r.AlreadyImported == nil {
		return errors.New("the confirm response has no already_imported")
	}
	if want, _ := strconv.Atoi(expected); *r.AlreadyImported != want {
		return fmt.Errorf("expected already_imported=%d, got %d", want, *r.AlreadyImported)
	}
	return nil
}

func theImportRegisteredInvoicePayments(ctx context.Context, expected string) error {
	r, err := confirmResult(ctx)
	if err != nil {
		return err
	}
	if want, _ := strconv.Atoi(expected); r.InvoicePaymentsCreated != want {
		return fmt.Errorf("expected invoice_payments_created=%d, got %d errors=%v", want, r.InvoicePaymentsCreated, r.Errors)
	}
	return nil
}

func theImportReportsAnErrorFor(ctx context.Context, description string) error {
	r, err := confirmResult(ctx)
	if err != nil {
		return err
	}
	for _, e := range r.Errors {
		if strings.Contains(e, description) {
			return nil
		}
	}
	return fmt.Errorf("expected an error for %q, got %v", description, r.Errors)
}

func markAsInvoicePayment(ctx context.Context, description, card, month string) error {
	w := world.From(ctx)
	item, err := payloadItem(w, description)
	if err != nil {
		return err
	}
	inv, err := invoiceOf(w, card, month)
	if err != nil {
		return err
	}
	item.InvoicePayment = &domain.InvoicePaymentLink{InvoiceID: *inv.ID, Kind: domain.InvoicePaymentKindSettlement}
	return nil
}

func theDatabaseFailsWhenSaving(ctx context.Context, description string) error {
	return world.From(ctx).FailSaving(description)
}

func theDatabaseRecovers(ctx context.Context) error {
	return world.From(ctx).ClearFaults()
}

func theOperationFailsUnexpectedly(ctx context.Context) error {
	w := world.From(ctx)
	resp := w.Last()
	if resp == nil {
		return errors.New("no operation was performed")
	}
	w.MarkAsserted()
	if resp.Status < http.StatusInternalServerError {
		return fmt.Errorf("expected a server error, got %s", resp)
	}
	return nil
}

func nothingOfTheDocumentWasSaved(ctx context.Context) error {
	w := world.From(ctx)
	var saved []string
	err := w.DB().Raw(`SELECT description FROM movements WHERE user_id = ? AND idempotency_hash IS NOT NULL ORDER BY description`, w.UserID).Scan(&saved).Error
	if err != nil {
		return err
	}
	if len(saved) > 0 {
		return fmt.Errorf("expected nothing of the document to be saved, found %d: %s", len(saved), strings.Join(saved, ", "))
	}
	return nil
}
