package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

func Open(path, bootstrapDir string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create SQLite database file: %w", err)
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return nil, fmt.Errorf("secure SQLite database file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close SQLite database file: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)

	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure SQLite (%s): %w", statement, err)
		}
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping SQLite database: %w", err)
	}

	if err := initialize(db, bootstrapDir); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func initialize(db *sql.DB, bootstrapDir string) error {
	schema, err := os.ReadFile(filepath.Join(bootstrapDir, "schema.sql"))
	if err != nil {
		return fmt.Errorf("read database schema: %w", err)
	}
	seed, err := os.ReadFile(filepath.Join(bootstrapDir, "seed.sql"))
	if err != nil {
		return fmt.Errorf("read database seed data: %w", err)
	}

	if _, err := db.Exec(string(schema)); err != nil {
		return fmt.Errorf("apply database schema: %w", err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		return fmt.Errorf("apply database seed data: %w", err)
	}

	_, err = db.Exec(
		"INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(1, ?)",
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("record database migration: %w", err)
	}
	if err := migrateLoanPaymentBalance(db); err != nil {
		return fmt.Errorf("migrate loan payment balance: %w", err)
	}
	_, err = db.Exec(
		"INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(2, ?)",
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("record database migration: %w", err)
	}
	if err := migrateLoanSourceActive(db); err != nil {
		return fmt.Errorf("migrate loan source active status: %w", err)
	}
	_, err = db.Exec(
		"INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(3, ?)",
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("record database migration: %w", err)
	}
	return nil
}

func migrateLoanSourceActive(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(loan_sources)")
	if err != nil {
		return err
	}
	hasActiveColumn := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "is_active" {
			hasActiveColumn = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if hasActiveColumn {
		return nil
	}
	_, err = db.Exec("ALTER TABLE loan_sources ADD COLUMN is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))")
	return err
}

func migrateLoanPaymentBalance(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(loan_payments)")
	if err != nil {
		return err
	}
	hasBalanceColumn := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "balance_used_idr" {
			hasBalanceColumn = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if hasBalanceColumn {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		"ALTER TABLE loan_payments RENAME TO loan_payments_before_balance",
		`CREATE TABLE loan_payments (
			id TEXT PRIMARY KEY,
			installment_id TEXT NOT NULL REFERENCES loan_installments(id),
			paid_on TEXT NOT NULL,
			amount_idr INTEGER NOT NULL CHECK (amount_idr >= 0),
			balance_used_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_used_idr >= 0),
			notes TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL,
			base_updated_at TEXT,
			last_modified_by TEXT NOT NULL,
			is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
			sync_status TEXT NOT NULL DEFAULT 'PENDING'
				CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT')),
			CHECK (amount_idr > 0 OR balance_used_idr > 0)
		)`,
		`INSERT INTO loan_payments(id,installment_id,paid_on,amount_idr,balance_used_idr,notes,updated_at,
			base_updated_at,last_modified_by,is_deleted,sync_status)
			SELECT id,installment_id,paid_on,amount_idr,0,notes,updated_at,base_updated_at,last_modified_by,
				is_deleted,sync_status FROM loan_payments_before_balance`,
		"DROP TABLE loan_payments_before_balance",
		"CREATE INDEX IF NOT EXISTS idx_loan_payments_date ON loan_payments(paid_on DESC) WHERE is_deleted = 0",
		"CREATE INDEX IF NOT EXISTS idx_loan_payments_installment ON loan_payments(installment_id) WHERE is_deleted = 0",
	} {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func Timestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func ParseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("date is required")
	}
	return time.Parse("2006-01-02", value)
}
