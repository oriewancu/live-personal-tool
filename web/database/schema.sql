PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS profile (
    id TEXT PRIMARY KEY CHECK (id = 'profile'),
    full_name TEXT NOT NULL DEFAULT '',
    date_of_birth TEXT,
    address TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    photo_path TEXT,
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);

CREATE TABLE IF NOT EXISTS fit_measurements (
    id TEXT PRIMARY KEY,
    measured_on TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('initial', 'progress')),
    weight_kg REAL NOT NULL CHECK (weight_kg > 0),
    height_cm REAL NOT NULL CHECK (height_cm > 0),
    waist_cm REAL CHECK (waist_cm IS NULL OR waist_cm > 0),
    neck_cm REAL CHECK (neck_cm IS NULL OR neck_cm > 0),
    resting_heart_rate_bpm INTEGER
        CHECK (resting_heart_rate_bpm IS NULL OR resting_heart_rate_bpm > 0),
    notes TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_fit_measurements_date
    ON fit_measurements(measured_on DESC) WHERE is_deleted = 0;
CREATE UNIQUE INDEX IF NOT EXISTS idx_fit_measurements_single_initial
    ON fit_measurements(kind) WHERE kind = 'initial' AND is_deleted = 0;

CREATE TABLE IF NOT EXISTS activities (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);

CREATE TABLE IF NOT EXISTS activity_logs (
    id TEXT PRIMARY KEY,
    activity_id TEXT NOT NULL REFERENCES activities(id),
    performed_on TEXT NOT NULL,
    duration_minutes INTEGER NOT NULL CHECK (duration_minutes > 0),
    distance_km REAL CHECK (distance_km IS NULL OR distance_km >= 0),
    calories INTEGER CHECK (calories IS NULL OR calories >= 0),
    perceived_effort INTEGER CHECK (perceived_effort IS NULL OR perceived_effort BETWEEN 1 AND 5),
    notes TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_activity_logs_date
    ON activity_logs(performed_on DESC) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_activity_logs_activity
    ON activity_logs(activity_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS vehicles (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    license_plate TEXT NOT NULL COLLATE NOCASE UNIQUE,
    vehicle_type TEXT NOT NULL CHECK (vehicle_type IN ('motorcycle', 'car')),
    location TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);

CREATE TABLE IF NOT EXISTS maintenance_categories (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    period_months INTEGER CHECK (period_months IS NULL OR period_months > 0),
    interval_km INTEGER CHECK (interval_km IS NULL OR interval_km > 0),
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);

CREATE TABLE IF NOT EXISTS maintenance_records (
    id TEXT PRIMARY KEY,
    vehicle_id TEXT NOT NULL REFERENCES vehicles(id),
    category_id TEXT NOT NULL REFERENCES maintenance_categories(id),
    maintenance_name TEXT NOT NULL,
    performed_on TEXT NOT NULL,
    odometer_km INTEGER CHECK (odometer_km IS NULL OR odometer_km >= 0),
    target_date TEXT,
    target_odometer_km INTEGER CHECK (target_odometer_km IS NULL OR target_odometer_km >= 0),
    notes TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_maintenance_records_date
    ON maintenance_records(performed_on DESC) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_maintenance_records_vehicle
    ON maintenance_records(vehicle_id, performed_on DESC) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_maintenance_records_category
    ON maintenance_records(category_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS maintenance_spare_parts (
    id TEXT PRIMARY KEY,
    maintenance_id TEXT NOT NULL REFERENCES maintenance_records(id),
    name TEXT NOT NULL,
    quantity REAL NOT NULL CHECK (quantity > 0),
    unit_price_idr INTEGER NOT NULL CHECK (unit_price_idr >= 0),
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_maintenance_spare_parts_record
    ON maintenance_spare_parts(maintenance_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS maintenance_service_fees (
    id TEXT PRIMARY KEY,
    maintenance_id TEXT NOT NULL REFERENCES maintenance_records(id),
    name TEXT NOT NULL,
    price_idr INTEGER NOT NULL CHECK (price_idr >= 0),
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_maintenance_service_fees_record
    ON maintenance_service_fees(maintenance_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS maintenance_images (
    id TEXT PRIMARY KEY,
    maintenance_id TEXT NOT NULL REFERENCES maintenance_records(id),
    file_path TEXT NOT NULL,
    original_name TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    byte_size INTEGER NOT NULL CHECK (byte_size >= 0),
    sha256 TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_maintenance_images_record
    ON maintenance_images(maintenance_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS loan_sources (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);

CREATE TABLE IF NOT EXISTS credit_loans (
    id TEXT PRIMARY KEY,
    source_id TEXT NOT NULL REFERENCES loan_sources(id),
    program_name TEXT NOT NULL,
    marketer TEXT NOT NULL DEFAULT '',
    principal_idr INTEGER NOT NULL CHECK (principal_idr > 0),
    term_months INTEGER NOT NULL CHECK (term_months > 0),
    interest_type TEXT NOT NULL CHECK (interest_type IN ('flat', 'float')),
    annual_rate_percent REAL NOT NULL CHECK (annual_rate_percent >= 0),
    started_on TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT'))
);
CREATE INDEX IF NOT EXISTS idx_credit_loans_source
    ON credit_loans(source_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS loan_installments (
    id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL REFERENCES credit_loans(id),
    installment_number INTEGER NOT NULL CHECK (installment_number > 0),
    due_on TEXT NOT NULL,
    installment_amount_idr INTEGER NOT NULL CHECK (installment_amount_idr >= 0),
    principal_installment_idr INTEGER NOT NULL CHECK (principal_installment_idr >= 0),
    interest_amount_idr INTEGER NOT NULL CHECK (interest_amount_idr >= 0),
    remaining_principal_idr INTEGER NOT NULL CHECK (remaining_principal_idr >= 0),
    updated_at TEXT NOT NULL,
    base_updated_at TEXT,
    last_modified_by TEXT NOT NULL,
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    sync_status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (sync_status IN ('SYNCED', 'PENDING', 'CONFLICT')),
    UNIQUE (loan_id, installment_number)
);
CREATE INDEX IF NOT EXISTS idx_loan_installments_due
    ON loan_installments(due_on) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS loan_payments (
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
);
CREATE INDEX IF NOT EXISTS idx_loan_payments_date
    ON loan_payments(paid_on DESC) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_loan_payments_installment
    ON loan_payments(installment_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS sync_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sync_conflicts (
    conflict_id TEXT PRIMARY KEY,
    entity_type TEXT NOT NULL,
    record_id TEXT NOT NULL,
    local_snapshot TEXT NOT NULL,
    remote_snapshot TEXT NOT NULL,
    remote_updated_at TEXT NOT NULL,
    detected_at TEXT NOT NULL,
    UNIQUE (entity_type, record_id)
);
