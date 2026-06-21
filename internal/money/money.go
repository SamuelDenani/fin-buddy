package money

import (
	"fmt"
	"strings"
)

// Money is an amount in integer cents. Floats never touch money.
type Money int64

// ParseMoney parses a user-entered amount into integer cents. This is the only
// place strings become Money; app internals see integers only.
//
//	centsMode=false: "50"->5000, "50,00"/"50.00"->5000, "1.234,56"->123456
//	centsMode=true : a bare integer is read as cents ("5"->5, "500"->500);
//	                 input containing a separator falls back to decimal parsing.
//
// The decimal separator is ',' or '.'; when both appear the rightmost is the
// decimal separator and the other is a thousands separator. Negative input is
// rejected — amounts are positive and the transaction type gives direction.
func ParseMoney(s string, centsMode bool) (Money, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "R$")
	s = strings.TrimPrefix(s, "r$")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty amount")
	}
	if strings.ContainsRune(s, '-') {
		return 0, fmt.Errorf("negative amount %q not allowed", s)
	}

	hasDot := strings.ContainsRune(s, '.')
	hasComma := strings.ContainsRune(s, ',')

	if centsMode && !hasDot && !hasComma {
		var cents int64
		for _, r := range s {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("invalid amount %q", s)
			}
			cents = cents*10 + int64(r-'0')
		}
		return Money(cents), nil
	}

	var decimalSep byte
	switch {
	case hasDot && hasComma:
		if strings.LastIndexByte(s, '.') > strings.LastIndexByte(s, ',') {
			decimalSep, s = '.', strings.ReplaceAll(s, ",", "")
		} else {
			decimalSep, s = ',', strings.ReplaceAll(s, ".", "")
		}
	case hasDot:
		decimalSep = '.'
	case hasComma:
		decimalSep = ','
	}

	intPart, fracPart := s, ""
	if decimalSep != 0 {
		i := strings.IndexByte(s, decimalSep)
		if strings.ContainsRune(s[i+1:], rune(decimalSep)) {
			return 0, fmt.Errorf("invalid amount %q", s)
		}
		intPart, fracPart = s[:i], s[i+1:]
		if len(fracPart) > 2 {
			return 0, fmt.Errorf("too many decimal places in %q", s)
		}
	}

	for len(fracPart) < 2 {
		fracPart += "0"
	}
	digits := intPart + fracPart
	if digits == "" {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	var cents int64
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid amount %q", s)
		}
		cents = cents*10 + int64(r-'0')
	}
	return Money(cents), nil
}

// String renders cents as a pt-BR currency string: 5000 -> "R$ 50,00",
// 123456 -> "R$ 1.234,56".
func (m Money) String() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign, v = "-", -v
	}
	reais := v / 100
	cents := v % 100

	r := fmt.Sprintf("%d", reais)
	var grouped strings.Builder
	for i, c := range r {
		if i > 0 && (len(r)-i)%3 == 0 {
			grouped.WriteByte('.')
		}
		grouped.WriteRune(c)
	}
	return fmt.Sprintf("%sR$ %s,%02d", sign, grouped.String(), cents)
}
