package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/SamuelDenani/fin-buddy/internal/model"
)

func TestUpgradeKeepsDataAndLeavesBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fin.db")

	// A database as version 1 left it.
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		string(body),
		"PRAGMA user_version = 1",
		"INSERT INTO categories(name, kind, created_at) VALUES('Food', 'expense', 1)",
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	s, err := OpenAt(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.GetCategoryByName("Food"); err != nil {
		t.Errorf("data lost in the upgrade: %v", err)
	}
	if err := s.AppendEvent(Event{Actor: "owner", Tool: "x", Target: "entry:1"}); err != nil {
		t.Errorf("events table missing: %v", err)
	}

	backups, _ := filepath.Glob(path + ".v1-*.bak")
	if len(backups) != 1 {
		t.Fatalf("want one backup, got %v", backups)
	}
	b, err := sql.Open("sqlite", backups[0])
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var version, categories int
	if err := b.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 1 {
		t.Errorf("backup is at version %d (%v), want 1", version, err)
	}
	if err := b.QueryRow("SELECT COUNT(*) FROM categories").Scan(&categories); err != nil || categories != 1 {
		t.Errorf("backup has %d categories (%v), want 1", categories, err)
	}
}

func TestInTxRollsBackEverything(t *testing.T) {
	s := newTestStore(t)
	catID, _ := s.CreateCategory(model.Category{Name: "Food"})
	methID, _ := s.CreatePaymentMethod(model.PaymentMethod{Name: "Card", Kind: model.KindCredit, Active: true})

	err := s.InTx(func(s *Store) error {
		// CreateInstallment opens its own InTx, which must join this one.
		if _, err := s.CreateInstallment(model.Installment{
			Total: 100, NParcels: 2, CategoryID: catID, MethodID: methID, Title: "x", StartDate: "2026-01-01",
		}); err != nil {
			return err
		}
		return ErrNotFound
	})
	if err != ErrNotFound {
		t.Fatalf("got %v, want the error from fn", err)
	}
	if txs, _ := s.ListTransactions(TxFilter{}); len(txs) != 0 {
		t.Errorf("%d transactions survived the rollback", len(txs))
	}
}
