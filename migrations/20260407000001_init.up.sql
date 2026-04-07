-- Initial baseline migration. Subsequent phases (P3 auth, P4 persona,
-- P5 reading, P6 payment) will add their own tables.
CREATE TABLE IF NOT EXISTS schema_baseline (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
