package money

import "testing"

func TestParseMoneyDecimal(t *testing.T) {
	cases := []struct {
		in   string
		want Money
	}{
		{"50", 5000},
		{"50,00", 5000},
		{"50.00", 5000},
		{"50,5", 5050},
		{"50.5", 5050},
		{"0", 0},
		{"0,01", 1},
		{"1234,56", 123456},
		{"1.234,56", 123456},
		{"1.000.000,00", 100000000},
		{"R$ 50,00", 5000},
		{"  50,00  ", 5000},
	}
	for _, c := range cases {
		got, err := ParseMoney(c.in, false)
		if err != nil {
			t.Errorf("ParseMoney(%q,false) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q,false) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMoneyCentsMode(t *testing.T) {
	cases := []struct {
		in   string
		want Money
	}{
		{"5", 5},      // bare integer is cents
		{"500", 500},  // -> R$ 5,00
		{"1", 1},      // -> R$ 0,01
		{"5,00", 500}, // separator present -> decimal fallback
		{"5.50", 550},
	}
	for _, c := range cases {
		got, err := ParseMoney(c.in, true)
		if err != nil {
			t.Errorf("ParseMoney(%q,true) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q,true) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMoneyErrors(t *testing.T) {
	cases := []string{"", "abc", "-50", "50,123", "5,0,0", "10a", "R$"}
	for _, in := range cases {
		if got, err := ParseMoney(in, false); err == nil {
			t.Errorf("ParseMoney(%q,false) expected error, got %d", in, got)
		}
	}
}

func TestMoneyString(t *testing.T) {
	cases := []struct {
		in   Money
		want string
	}{
		{5000, "R$ 50,00"},
		{1, "R$ 0,01"},
		{0, "R$ 0,00"},
		{123456, "R$ 1.234,56"},
		{100000000, "R$ 1.000.000,00"},
		{-5000, "-R$ 50,00"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.want {
			t.Errorf("Money(%d).String() = %q, want %q", int64(c.in), got, c.want)
		}
	}
}
