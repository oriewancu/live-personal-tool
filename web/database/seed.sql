INSERT OR IGNORE INTO activities
    (id, name, updated_at, base_updated_at, last_modified_by, is_deleted, sync_status)
VALUES
    ('seed-activity-walk', 'Walk', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-activity-bike', 'Stationary bike', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-activity-weights', 'Weight training', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-activity-swim', 'Swimming', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED');

INSERT OR IGNORE INTO maintenance_categories
    (id, name, period_months, interval_km, updated_at, base_updated_at, last_modified_by, is_deleted, sync_status)
VALUES
    ('seed-category-routine', 'Routine', NULL, NULL, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-category-engine', 'Engine', NULL, NULL, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-category-electrical', 'Electrical', NULL, NULL, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-category-undercarriage', 'Undercarriage', NULL, NULL, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED'),
    ('seed-category-body', 'Body', NULL, NULL, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', 'seed', 0, 'SYNCED');
