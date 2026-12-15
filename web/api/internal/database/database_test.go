package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestMigrateLoanPaymentBalancePreservesExistingPayments(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "migration.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
		PRAGMA foreign_keys = ON;
		CREATE TABLE loan_installments (id TEXT PRIMARY KEY);
		INSERT INTO loan_installments(id) VALUES('installment');
		CREATE TABLE loan_payments (
			id TEXT PRIMARY KEY,
			installment_id TEXT NOT NULL REFERENCES loan_installments(id),
			paid_on TEXT NOT NULL,
			amount_idr INTEGER NOT NULL CHECK (amount_idr > 0),
			notes TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL,
			base_updated_at TEXT,
			last_modified_by TEXT NOT NULL,
			is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
			sync_status TEXT NOT NULL DEFAULT 'PENDING'
				CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
		);
		CREATE INDEX idx_loan_payments_date ON loan_payments(paid_on DESC) WHERE is_deleted = 0;
		CREATE INDEX idx_loan_payments_installment ON loan_payments(installment_id) WHERE is_deleted = 0;
		INSERT INTO loan_payments(id,installment_id,paid_on,amount_idr,notes,updated_at,last_modified_by)
			VALUES('legacy','installment','2026-01-01',1500,'legacy payment','2026-01-01T00:00:00Z','test');
	`)
	if err != nil {
		t.Fatal(err)
	}

	if err := migrateLoanPaymentBalance(db); err != nil {
		t.Fatal(err)
	}
	var amount, balanceUsed int64
	if err := db.QueryRow(`SELECT amount_idr,balance_used_idr FROM loan_payments WHERE id='legacy'`).
		Scan(&amount, &balanceUsed); err != nil {
		t.Fatal(err)
	}
	if amount != 1500 || balanceUsed != 0 {
		t.Fatalf("migrated payment = (%d, %d), want (1500, 0)", amount, balanceUsed)
	}
	if _, err := db.Exec(`INSERT INTO loan_payments(id,installment_id,paid_on,amount_idr,balance_used_idr,
		updated_at,last_modified_by) VALUES('balance-only','installment','2026-01-02',0,500,'2026-01-02T00:00:00Z','test')`); err != nil {
		t.Fatalf("insert balance-only payment: %v", err)
	}
}

func TestMigrateLoanSourceActivePreservesExistingSources(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "source-migration.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`CREATE TABLE loan_sources (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		address TEXT NOT NULL DEFAULT ''
	);
	INSERT INTO loan_sources(id,name) VALUES('legacy','Legacy lender');`); err != nil {
		t.Fatal(err)
	}
	if err := migrateLoanSourceActive(db); err != nil {
		t.Fatal(err)
	}

	var active bool
	if err := db.QueryRow(`SELECT is_active FROM loan_sources WHERE id='legacy'`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("existing source should remain active after migration")
	}
}
