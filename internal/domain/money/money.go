package money

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

const (
	maxSafeInteger    = 1<<53 - 1
	maxLiteralLength  = 512
	maxExponentLength = 4
)

var (
	ErrInvalidCents = errors.New("cents must be an integer between -(2^53-1) and 2^53-1")
	ErrInvalidValue = errors.New("amount must be a number within the supported range")
	ErrConflict     = errors.New("amount and its _cents pair represent different values")
)

type (
	Cents int64
	Reais int64
)

func (c Cents) Abs() Cents {
	if c < 0 {
		return -c
	}
	return c
}

func (c Cents) Reais() Reais { return Reais(c) }

func (c Cents) Float() float64 { return float64(c) / 100 }

func (c Cents) Decimal() string {
	sign := ""
	v := int64(c)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

func (c Cents) Div(n int) Cents {
	d := int64(n)
	q, r := int64(c)/d, int64(c)%d
	if 2*absInt(r) >= absInt(d) {
		if (c < 0) == (d < 0) {
			q++
		} else {
			q--
		}
	}
	return Cents(q)
}

func (c *Cents) UnmarshalJSON(data []byte) error {
	s := string(data)
	if s == "null" {
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v > maxSafeInteger || v < -maxSafeInteger {
		return fmt.Errorf("%w: %s", ErrInvalidCents, s)
	}
	*c = Cents(v)
	return nil
}

func (r Reais) MarshalJSON() ([]byte, error) {
	s := Cents(r).Decimal()
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return []byte(s), nil
}

func (r *Reais) UnmarshalJSON(data []byte) error {
	s := string(data)
	if s == "null" {
		return nil
	}
	c, err := parseDecimal(s)
	if err != nil {
		return err
	}
	*r = Reais(c)
	return nil
}

func FromFloat(v float64) Cents {
	c, err := parseDecimal(strconv.FormatFloat(v, 'f', -1, 64))
	if err != nil {
		switch {
		case v > 0:
			return maxSafeInteger
		case v < 0:
			return -maxSafeInteger
		}
		return 0
	}
	return c
}

func Resolve(reais *Reais, cents *Cents) (*Cents, error) {
	switch {
	case reais == nil:
		return cents, nil
	case cents == nil:
		v := Cents(*reais)
		return &v, nil
	case Cents(*reais) != *cents:
		return nil, ErrConflict
	}
	return cents, nil
}

func Assign(dst *Cents, field string, reais *Reais, cents *Cents) error {
	v, err := Resolve(reais, cents)
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	if v != nil {
		*dst = *v
	}
	return nil
}

func parseDecimal(s string) (Cents, error) {
	invalid := fmt.Errorf("%w: %s", ErrInvalidValue, s)
	if len(s) == 0 || len(s) > maxLiteralLength {
		return 0, ErrInvalidValue
	}

	negative := s[0] == '-'
	mantissa := strings.TrimPrefix(s, "-")

	exponent := 0
	if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
		text := mantissa[i+1:]
		if len(strings.TrimLeft(text, "+-0")) > maxExponentLength {
			return 0, invalid
		}
		e, err := strconv.Atoi(text)
		if err != nil {
			return 0, invalid
		}
		mantissa, exponent = mantissa[:i], e
	}

	integer, fraction, _ := strings.Cut(mantissa, ".")
	digits := integer + fraction
	if integer == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, invalid
	}

	point := len(integer) + exponent + 2
	trimmed := strings.TrimLeft(digits, "0")
	point -= len(digits) - len(trimmed)
	digits = trimmed

	if digits == "" || point < 0 {
		return 0, nil
	}
	if point > len("9007199254740991") {
		return 0, invalid
	}

	whole, rest := digits, ""
	if point < len(digits) {
		whole, rest = digits[:point], digits[point:]
	} else {
		whole += strings.Repeat("0", point-len(digits))
	}

	var v int64
	if whole != "" {
		parsed, err := strconv.ParseInt(whole, 10, 64)
		if err != nil {
			return 0, invalid
		}
		v = parsed
	}
	if rest != "" && rest[0] >= '5' {
		v++
	}
	if v > maxSafeInteger {
		return 0, invalid
	}
	if negative {
		v = -v
	}
	return Cents(v), nil
}

func absInt(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func Decode(data []byte, aux, target any) error {
	err := json.Unmarshal(data, aux)
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field == "" {
		typeErr.Type = reflect.TypeOf(target).Elem()
	}
	return err
}
