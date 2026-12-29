package money_test

import (
	"encoding/json"
	"testing"

	"personal-finance/internal/domain/money"

	"github.com/stretchr/testify/assert"
)

func TestReais_UnmarshalJSON(t *testing.T) {
	tests := map[string]struct {
		input       string
		expected    money.Reais
		expectedErr error
	}{
		"integer":                       {input: `100`, expected: 10000},
		"one decimal":                   {input: `-45.9`, expected: -4590},
		"half cent goes away from zero": {input: `1.005`, expected: 101},
		"negative half cent":            {input: `-1.005`, expected: -101},
		"ten and half cent":             {input: `10.005`, expected: 1001},
		"float residue":                 {input: `3367.5800000000004`, expected: 336758},
		"below half":                    {input: `1.0049999999999999999`, expected: 100},
		"sub cent":                      {input: `0.001`, expected: 0},
		"half of a cent":                {input: `0.005`, expected: 1},
		"tiny":                          {input: `1e-400`, expected: 0},
		"exponent":                      {input: `1e2`, expected: 10000},
		"negative exponent":             {input: `4590E-2`, expected: 4590},
		"zero":                          {input: `0`, expected: 0},
		"string":                        {input: `"10"`, expectedErr: money.ErrInvalidValue},
		"boolean":                       {input: `true`, expectedErr: money.ErrInvalidValue},
		"out of range":                  {input: `1e30`, expectedErr: money.ErrInvalidValue},
		"huge exponent":                 {input: `1e1000000`, expectedErr: money.ErrInvalidValue},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var got money.Reais

			err := json.Unmarshal([]byte(tc.input), &got)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestCents_UnmarshalJSON(t *testing.T) {
	tests := map[string]struct {
		input       string
		expected    money.Cents
		expectedErr error
	}{
		"integer":       {input: `-4590`, expected: -4590},
		"largest":       {input: `9007199254740991`, expected: 9007199254740991},
		"smallest":      {input: `-9007199254740991`, expected: -9007199254740991},
		"above range":   {input: `9007199254740992`, expectedErr: money.ErrInvalidCents},
		"below range":   {input: `-9007199254740992`, expectedErr: money.ErrInvalidCents},
		"fraction":      {input: `10.5`, expectedErr: money.ErrInvalidCents},
		"zero fraction": {input: `10.0`, expectedErr: money.ErrInvalidCents},
		"exponent":      {input: `1e3`, expectedErr: money.ErrInvalidCents},
		"string":        {input: `"10"`, expectedErr: money.ErrInvalidCents},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var got money.Cents

			err := json.Unmarshal([]byte(tc.input), &got)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestFormatting(t *testing.T) {
	tests := map[string]struct {
		cents   money.Cents
		decimal string
		json    string
	}{
		"negative":       {cents: -4590, decimal: "-45.90", json: `-45.9`},
		"zero":           {cents: 0, decimal: "0.00", json: `0`},
		"round":          {cents: 10000, decimal: "100.00", json: `100`},
		"cents":          {cents: 336758, decimal: "3367.58", json: `3367.58`},
		"negative cents": {cents: -5, decimal: "-0.05", json: `-0.05`},
		"large":          {cents: 12345678999, decimal: "123456789.99", json: `123456789.99`},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			encoded, err := json.Marshal(tc.cents.Reais())

			assert.NoError(t, err)
			assert.Equal(t, tc.json, string(encoded))
			assert.Equal(t, tc.decimal, tc.cents.Decimal())
		})
	}
}

func TestFromFloat(t *testing.T) {
	tests := map[string]struct {
		input    float64
		expected money.Cents
	}{
		"half cent":          {input: 1.005, expected: 101},
		"negative half cent": {input: -1.005, expected: -101},
		"residue":            {input: 3367.5800000000004, expected: 336758},
		"sum of dimes":       {input: 0.1 + 0.2, expected: 30},
		"zero":               {input: 0, expected: 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, money.FromFloat(tc.input))
		})
	}
}

func TestCents_Div(t *testing.T) {
	tests := map[string]struct {
		cents    money.Cents
		divisor  int
		expected money.Cents
	}{
		"exact":         {cents: 9000, divisor: 3, expected: 3000},
		"rounds down":   {cents: 10000, divisor: 3, expected: 3333},
		"rounds up":     {cents: 20000, divisor: 3, expected: 6667},
		"half":          {cents: 5, divisor: 2, expected: 3},
		"negative half": {cents: -5, divisor: 2, expected: -3},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.cents.Div(tc.divisor))
		})
	}
}

func TestResolve(t *testing.T) {
	reais := func(v money.Reais) *money.Reais { return &v }
	cents := func(v money.Cents) *money.Cents { return &v }
	tests := map[string]struct {
		reais       *money.Reais
		cents       *money.Cents
		expected    *money.Cents
		expectedErr error
	}{
		"neither":      {},
		"only reais":   {reais: reais(1000), expected: cents(1000)},
		"only cents":   {cents: cents(1000), expected: cents(1000)},
		"both equal":   {reais: reais(1000), cents: cents(1000), expected: cents(1000)},
		"both zero":    {reais: reais(0), cents: cents(0), expected: cents(0)},
		"conflict":     {reais: reais(1000), cents: cents(1001), expectedErr: money.ErrConflict},
		"zero against": {reais: reais(0), cents: cents(500), expectedErr: money.ErrConflict},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := money.Resolve(tc.reais, tc.cents)

			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Equal(t, tc.expected, got)
		})
	}
}
