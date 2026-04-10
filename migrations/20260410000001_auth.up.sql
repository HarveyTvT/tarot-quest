CREATE TABLE IF NOT EXISTS users (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    phone      VARCHAR(20)  NULL,
    wechat_openid  VARCHAR(64)  NULL,
    wechat_unionid VARCHAR(64)  NULL,
    nickname   VARCHAR(64)  NOT NULL DEFAULT '',
    avatar_url VARCHAR(512) NULL,
    role       ENUM('user','admin') NOT NULL DEFAULT 'user',
    tier       ENUM('free','paid')  NOT NULL DEFAULT 'free',
    paid_until DATETIME     NULL,
    status     ENUM('active','banned') NOT NULL DEFAULT 'active',
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_phone (phone),
    UNIQUE KEY uk_wechat_openid (wechat_openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sms_codes (
    id          BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    phone       VARCHAR(20) NOT NULL,
    code        VARCHAR(8)  NOT NULL,
    purpose     ENUM('login','bind') NOT NULL,
    expires_at  DATETIME    NOT NULL,
    consumed_at DATETIME    NULL,
    created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_phone_purpose (phone, purpose)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sessions (
    id                 BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id            BIGINT       NOT NULL,
    refresh_token_hash CHAR(64)     NOT NULL,
    user_agent         VARCHAR(256) NULL,
    expires_at         DATETIME     NOT NULL,
    created_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_refresh_token_hash (refresh_token_hash),
    KEY idx_user_id (user_id),
    CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
