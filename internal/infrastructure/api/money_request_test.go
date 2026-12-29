package api

import (
	"encoding/json"
	"testing"

	"personal-finance/internal/domain/money"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/assert"
)

func TestMoneyRequestBodies(t *testing.T) {
	const wallets = `"origin_wallet_id":"11111111-1111-1111-1111-111111111111","destination_wallet_id":"22222222-2222-2222-2222-222222222222","date":"2026-03-05"`

	targets := map[string]func(fields string) (money.Cents, error){
		"estimate amount": func(fields string) (money.Cents, error) {
			var v estimateAmountRequest
			err := binding.JSON.BindBody([]byte(`{`+fields+`}`), &v)
			return v.Amount, err
		},
		"invoice payment": func(fields string) (money.Cents, error) {
			var v PayInvoiceRequest
			err := json.Unmarshal([]byte(`{`+fields+`}`), &v)
			if v.Amount == nil {
				return 0, err
			}
			return *v.Amount, err
		},
		"advance payment": func(fields string) (money.Cents, error) {
			var v AdvancePaymentRequest
			err := json.Unmarshal([]byte(`{`+fields+`}`), &v)
			return v.Amount, err
		},
		"transfer": func(fields string) (money.Cents, error) {
			var v TransferRequest
			err := json.Unmarshal([]byte(`{`+wallets+`,`+fields+`}`), &v)
			return v.Amount, err
		},
		"transfer update": func(fields string) (money.Cents, error) {
			var v UpdateTransferRequest
			err := json.Unmarshal([]byte(`{`+wallets+`,`+fields+`}`), &v)
			return v.Amount, err
		},
	}

	cases := map[string]struct {
		fields      string
		expected    money.Cents
		expectedErr error
	}{
		"only reais": {fields: `"amount":150.5`, expected: 15050},
		"only cents": {fields: `"amount_cents":15050`, expected: 15050},
		"both equal": {fields: `"amount":150.5,"amount_cents":15050`, expected: 15050},
		"conflict":   {fields: `"amount":150.5,"amount_cents":15051`, expectedErr: money.ErrConflict},
		"fraction":   {fields: `"amount_cents":1.5`, expectedErr: money.ErrInvalidCents},
	}

	for targetName, decode := range targets {
		for caseName, tc := range cases {
			t.Run(targetName+"/"+caseName, func(t *testing.T) {
				got, err := decode(tc.fields)

				assert.ErrorIs(t, err, tc.expectedErr)
				assert.Equal(t, tc.expected, got)
			})
		}
	}
}
