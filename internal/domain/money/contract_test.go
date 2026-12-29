package money_test

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"
	"personal-finance/internal/domain/output"
	"personal-finance/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var moneyKeys = map[string]bool{
	"amount": true, "balance": true, "initial_balance": true, "credit_limit": true,
	"advance_paid_amount": true, "remaining_amount": true, "total_amount": true,
	"expense": true, "income": true, "period_balance": true, "net": true, "total": true,
	"total_income": true, "total_expense": true,
	"budgeted": true, "realized": true, "realized_paid": true, "consolidated": true, "result": true,
}

const filledCents = -336758

func TestMoneyResponsesCarryTheCentsPair(t *testing.T) {
	responses := []any{
		domain.Movement{}, domain.RecurrentMovement{}, domain.Wallet{}, domain.CreditCard{},
		domain.CreditCardWithOpenInvoices{}, domain.Invoice{}, domain.DetailedInvoice{},
		domain.Balance{}, domain.DashboardSummary{}, domain.EstimateCategories{},
		domain.EstimateSubCategories{}, domain.StatementExtractResult{},
		output.MovementOutput{}, output.WalletOutput{}, output.CreditCardOutput{},
		output.CreditCardWithOpenInvoicesOutput{}, output.InvoiceOutput{},
		output.InvoiceWithAdvancePaymentsOutput{}, output.DetailedInvoiceOutput{},
		output.BalanceOutput{}, output.EstimateSummaryOutput{},
		model.Movement{}, model.RecurrentMovement{}, model.Wallet{}, model.Balance{},
		model.EstimateCategories{}, model.EstimateSubCategories{},
		model.MovementOutput{}, model.WalletOutput{}, model.BalanceOutput{},
		model.OutputEstimateCategories{}, model.OutputEstimateSubCategories{},
	}

	for _, response := range responses {
		t.Run(reflect.TypeOf(response).String(), func(t *testing.T) {
			value := reflect.New(reflect.TypeOf(response)).Elem()
			fill(value, 0)

			encoded, err := json.Marshal(value.Interface())
			require.NoError(t, err)
			decoder := json.NewDecoder(strings.NewReader(string(encoded)))
			decoder.UseNumber()
			var document any
			require.NoError(t, decoder.Decode(&document))

			assert.Positive(t, assertPairs(t, "$", document), "no money field was found in %s", encoded)
		})
	}
}

func TestUserDataExportStaysInReais(t *testing.T) {
	var export domain.UserDataExport
	fill(reflect.ValueOf(&export).Elem(), 0)

	encoded, err := json.Marshal(export)

	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "_cents")
	assert.Contains(t, string(encoded), `"amount":-3367.58`)
}

func assertPairs(t *testing.T, path string, node any) int {
	found := 0
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if number, ok := child.(json.Number); ok && moneyKeys[key] {
				found++
				reais, err := number.Float64()
				require.NoError(t, err)
				_, decimals, _ := strings.Cut(number.String(), ".")
				assert.LessOrEqual(t, len(decimals), 2, "%s.%s has more than 2 decimals: %s", path, key, number)

				pair, ok := value[key+"_cents"].(json.Number)
				if !assert.True(t, ok, "%s.%s has no _cents pair", path, key) {
					continue
				}
				cents, err := pair.Int64()
				assert.NoError(t, err, "%s.%s_cents is not an integer", path, key)
				assert.Equal(t, int64(math.Round(reais*100)), cents, "%s.%s differs from its pair", path, key)
				continue
			}
			found += assertPairs(t, path+"."+key, child)
		}
	case []any:
		for _, child := range value {
			found += assertPairs(t, path+"[]", child)
		}
	}
	return found
}

func fill(value reflect.Value, depth int) {
	if depth > 8 || !value.CanSet() {
		return
	}
	switch value.Type() {
	case reflect.TypeOf(money.Cents(0)), reflect.TypeOf(money.Reais(0)):
		value.SetInt(filledCents)
		return
	}
	switch value.Kind() {
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fill(value.Elem(), depth+1)
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fill(value.Index(0), depth+1)
	case reflect.Struct:
		if value.Type().PkgPath() == "time" {
			return
		}
		for i := range value.NumField() {
			fill(value.Field(i), depth+1)
		}
	}
}
