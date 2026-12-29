package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/scurve-accomplishment-billing-statement/internal/scurve"
)

func tempData(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "scurve-data.json")
}

func TestStoreRoundTrip(t *testing.T) {
	path := tempData(t)
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *scurve.Register) error {
		r.Project.Name = "Test Road"
		_, err := r.PutItem(scurve.BOQItem{ItemNo: "A", Description: "work", Unit: "lot", ContractQty: 1000, UnitPrice: 100000})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Reopen and confirm it persisted.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s2.Read(func(r *scurve.Register) {
		if r.Project.Name != "Test Road" || len(r.Items) != 1 {
			t.Fatalf("reopened register = %+v", r)
		}
	})
}

func TestStoreRefusesEmptyFile(t *testing.T) {
	// Trap 23: an empty data file is a cut-off one, not a new register. Opening
	// it as new would hide the loss of every billing.
	path := tempData(t)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file was opened as a blank register")
	}
}

func TestStoreRefusesCorruptJSON(t *testing.T) {
	path := tempData(t)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file was accepted")
	}
}

func TestWriteRollsBackOnError(t *testing.T) {
	path := tempData(t)
	s, _ := OpenStore(path)
	s.Write(func(r *scurve.Register) error {
		r.Project.Name = "kept"
		return nil
	})
	// A failing write must not change memory or disk.
	err := s.Write(func(r *scurve.Register) error {
		r.Project.Name = "lost"
		return errContext()
	})
	if err == nil {
		t.Fatal("expected the write to fail")
	}
	s.Read(func(r *scurve.Register) {
		if r.Project.Name != "kept" {
			t.Fatalf("name = %q, want the failed write rolled back to \"kept\"", r.Project.Name)
		}
	})
}

func errContext() error { return os.ErrInvalid }
