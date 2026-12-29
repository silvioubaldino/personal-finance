package money_test

import (
	"encoding/json"
	"testing"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"
	"personal-finance/internal/model"

	"github.com/stretchr/testify/assert"
)

func TestRequestsAcceptEitherSideOfThePair(t *testing.T) {
	targets := map[string]struct {
		field  string
		decode func(body []byte) (money.Cents, error)
	}{
		"movement": {field: "amount", decode: func(body []byte) (money.Cents, error) {
			var v domain.Movement
			err := json.Unmarshal(body, &v)
			return v.Amount, err
		}},
		"legacy movement": {field: "amount", decode: func(body []byte) (money.Cents, error) {
			var v model.Movement
			err := json.Unmarshal(body, &v)
			return v.Amount, err
		}},
		"wallet balance": {field: "balance", decode: func(body []byte) (money.Cents, error) {
			var v domain.Wallet
			err := json.Unmarshal(body, &v)
			return v.Balance, err
		}},
		"legacy wallet initial balance": {field: "initial_balance", decode: func(body []byte) (money.Cents, error) {
			var v model.Wallet
			err := json.Unmarshal(body, &v)
			return v.InitialBalance, err
		}},
		"credit card": {field: "credit_limit", decode: func(body []byte) (money.Cents, error) {
			var v domain.CreditCard
			err := json.Unmarshal(body, &v)
			return v.CreditLimit, err
		}},
		"estimate category": {field: "amount", decode: func(body []byte) (money.Cents, error) {
			var v domain.EstimateCategories
			err := json.Unmarshal(body, &v)
			return v.Amount, err
		}},
		"legacy estimate sub category": {field: "amount", decode: func(body []byte) (money.Cents, error) {
			var v model.EstimateSubCategories
			err := json.Unmarshal(body, &v)
			return v.Amount, err
		}},
		"imported line": {field: "amount", decode: func(body []byte) (money.Cents, error) {
			var v domain.ExtractedMovement
			err := json.Unmarshal(body, &v)
			return v.Amount, err
		}},
	}

	cases := map[string]struct {
		body        func(field string) string
		expected    money.Cents
		expectedErr error
	}{
		"only reais": {body: func(f string) string { return `{"` + f + `":3367.5800000000004}` }, expected: 336758},
		"only cents": {body: func(f string) string { return `{"` + f + `_cents":336758}` }, expected: 336758},
		"both equal": {body: func(f string) string { return `{"` + f + `":10.005,"` + f + `_cents":1001}` }, expected: 1001},
		"conflict":   {body: func(f string) string { return `{"` + f + `":10,"` + f + `_cents":1001}` }, expectedErr: money.ErrConflict},
		"neither":    {body: func(string) string { return `{}` }},
		"zero":       {body: func(f string) string { return `{"` + f + `_cents":0}` }},
		"fraction":   {body: func(f string) string { return `{"` + f + `_cents":10.5}` }, expectedErr: money.ErrInvalidCents},
		"string":     {body: func(f string) string { return `{"` + f + `":"10"}` }, expectedErr: money.ErrInvalidValue},
	}

	for targetName, target := range targets {
		for caseName, tc := range cases {
			t.Run(targetName+"/"+caseName, func(t *testing.T) {
				got, err := target.decode([]byte(tc.body(target.field)))

				assert.ErrorIs(t, err, tc.expectedErr)
				assert.Equal(t, tc.expected, got)
			})
		}
	}
}
