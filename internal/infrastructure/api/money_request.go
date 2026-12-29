package api

import (
	"encoding/json"

	"personal-finance/internal/domain/money"
)

type amountPair struct {
	Amount      *money.Reais `json:"amount"`
	AmountCents *money.Cents `json:"amount_cents"`
}

func (p amountPair) resolve() (*money.Cents, error) {
	return money.Resolve(p.Amount, p.AmountCents)
}

func unmarshalWithAmount(data []byte, rest any) (*money.Cents, error) {
	if err := json.Unmarshal(data, rest); err != nil {
		return nil, err
	}
	var pair amountPair
	if err := json.Unmarshal(data, &pair); err != nil {
		return nil, err
	}
	return pair.resolve()
}

type estimateAmountRequest struct {
	Amount money.Cents
}

func (r *estimateAmountRequest) UnmarshalJSON(data []byte) error {
	amount, err := unmarshalWithAmount(data, &struct{}{})
	if err != nil {
		return err
	}
	if amount != nil {
		r.Amount = *amount
	}
	return nil
}

func (r *PayInvoiceRequest) UnmarshalJSON(data []byte) error {
	type alias PayInvoiceRequest
	rest := struct {
		*alias
		Amount json.RawMessage `json:"amount,omitempty"`
	}{alias: (*alias)(r)}
	amount, err := unmarshalWithAmount(data, &rest)
	if err != nil {
		return err
	}
	r.Amount = amount
	return nil
}

func (r *AdvancePaymentRequest) UnmarshalJSON(data []byte) error {
	type alias AdvancePaymentRequest
	rest := struct {
		*alias
		Amount json.RawMessage `json:"amount"`
	}{alias: (*alias)(r)}
	return assignAmount(data, &rest, &r.Amount)
}

func (r *TransferRequest) UnmarshalJSON(data []byte) error {
	type alias TransferRequest
	rest := struct {
		*alias
		Amount json.RawMessage `json:"amount"`
	}{alias: (*alias)(r)}
	return assignAmount(data, &rest, &r.Amount)
}

func (r *UpdateTransferRequest) UnmarshalJSON(data []byte) error {
	type alias UpdateTransferRequest
	rest := struct {
		*alias
		Amount json.RawMessage `json:"amount"`
	}{alias: (*alias)(r)}
	return assignAmount(data, &rest, &r.Amount)
}

func assignAmount(data []byte, rest any, dst *money.Cents) error {
	amount, err := unmarshalWithAmount(data, rest)
	if err != nil {
		return err
	}
	if amount != nil {
		*dst = *amount
	}
	return nil
}
