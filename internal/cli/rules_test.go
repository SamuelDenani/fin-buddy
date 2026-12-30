package cli

import (
	"strings"
	"testing"
)

func TestTxRmRefusesInstallmentParcel(t *testing.T) {
	newLedger(t)
	mustFin(t, "add", "expense", "-a", "100,00", "-c", "Food", "-t", "Phone", "--card", "Card", "--parcels", "3", "-d", "2026-01-10")
	before := mustFin(t, "installment", "show", "1")

	_, err := fin(t, "tx", "rm", "2")
	if err == nil {
		t.Fatal("deleting a single parcel succeeded; the parcels no longer sum to the total")
	}
	if !strings.Contains(err.Error(), "fin installment rm 1") {
		t.Errorf("error does not say what to do instead: %v", err)
	}
	if after := mustFin(t, "installment", "show", "1"); after != before {
		t.Errorf("parcels changed:\n%s\nwant:\n%s", after, before)
	}
}

func TestTxEditRefusesCategoryOfTheOtherType(t *testing.T) {
	newLedger(t)
	mustFin(t, "add", "expense", "-a", "10,00", "-c", "Food", "-t", "Lunch", "-d", "2026-01-10")
	before := mustFin(t, "list")

	if _, err := fin(t, "tx", "edit", "1", "-c", "Salary"); err == nil {
		t.Fatal("an expense was moved to an income-only category")
	}
	if after := mustFin(t, "list"); after != before {
		t.Errorf("transaction changed:\n%s\nwant:\n%s", after, before)
	}
}

func TestRecurringRmKeepsGeneratedTransactions(t *testing.T) {
	newLedger(t)
	mustFin(t, "add", "expense", "-a", "9,99", "-c", "Food", "-t", "Sub", "-r", "-f", "monthly", "--day", "11", "-d", "2026-01-01", "-e", "2026-03-31")
	before := mustFin(t, "list")
	if n := strings.Count(before, "Sub"); n != 3 {
		t.Fatalf("setup: want 3 generated transactions, got %d", n)
	}

	mustFin(t, "recurring", "rm", "1")

	if left := mustFin(t, "recurring", "ls", "--all"); strings.Contains(left, "Sub") {
		t.Errorf("rule still listed:\n%s", left)
	}
	if after := mustFin(t, "list"); after != before {
		t.Errorf("generated transactions changed:\n%s\nwant:\n%s", after, before)
	}
}

func TestZeroAmountIsRefused(t *testing.T) {
	newLedger(t)
	mustFin(t, "add", "expense", "-a", "10,00", "-c", "Food", "-t", "Lunch", "-d", "2026-01-10")
	mustFin(t, "add", "expense", "-a", "100,00", "-c", "Food", "-t", "Phone", "--card", "Card", "--parcels", "2", "-d", "2026-01-10")
	before := mustFin(t, "list")

	for _, args := range [][]string{
		{"add", "expense", "-a", "0", "-c", "Food", "-t", "Zero"},
		{"add", "income", "-a", "0,00", "-c", "Salary", "-t", "Zero"},
		{"tx", "edit", "1", "-a", "0"},
		{"installment", "edit", "1", "-t", "0"},
	} {
		if _, err := fin(t, args...); err == nil {
			t.Errorf("fin %s accepted a zero amount", strings.Join(args, " "))
		}
	}
	if after := mustFin(t, "list"); after != before {
		t.Errorf("ledger changed:\n%s\nwant:\n%s", after, before)
	}

	// Zero is a real budget: "spend nothing here this month".
	mustFin(t, "budget", "set", "-c", "Food", "-a", "0", "-m", "2026-01")
}
