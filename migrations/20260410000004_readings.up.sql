CREATE TABLE IF NOT EXISTS readings (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT       NULL,
    anon_session_id CHAR(36)     NULL,
    persona_id      BIGINT       NOT NULL,
    deck_id         BIGINT       NOT NULL,
    spread_id       BIGINT       NOT NULL,
    question        TEXT         NOT NULL,
    status          ENUM('drawn','interpreted','closed') NOT NULL DEFAULT 'drawn',
    follow_up_count INT          NOT NULL DEFAULT 0,
    started_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    closed_at       DATETIME     NULL,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY idx_user_started (user_id, started_at DESC),
    KEY idx_anon_session (anon_session_id),
    CONSTRAINT fk_readings_user FOREIGN KEY (user_id) REFERENCES users(id),
    CONSTRAINT fk_readings_persona FOREIGN KEY (persona_id) REFERENCES personas(id),
    CONSTRAINT fk_readings_deck FOREIGN KEY (deck_id) REFERENCES decks(id),
    CONSTRAINT fk_readings_spread FOREIGN KEY (spread_id) REFERENCES spreads(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS reading_cards (
    id             BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    reading_id     BIGINT NOT NULL,
    position_index INT    NOT NULL,
    card_id        BIGINT NOT NULL,
    reversed       BOOL   NOT NULL DEFAULT FALSE,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_reading_position (reading_id, position_index),
    CONSTRAINT fk_rcards_reading FOREIGN KEY (reading_id) REFERENCES readings(id) ON DELETE CASCADE,
    CONSTRAINT fk_rcards_card FOREIGN KEY (card_id) REFERENCES cards(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS reading_messages (
    id                BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    reading_id        BIGINT        NOT NULL,
    role              ENUM('user','assistant','system') NOT NULL,
    content           MEDIUMTEXT    NOT NULL,
    audio_object_key  VARCHAR(512)  NULL,
    audio_duration_ms INT           NULL,
    audio_error       VARCHAR(256)  NULL,
    tokens_prompt     INT           NULL,
    tokens_completion INT           NULL,
    llm_provider_name VARCHAR(64)   NULL,
    llm_model         VARCHAR(128)  NULL,
    tts_provider_name VARCHAR(64)   NULL,
    tts_voice_id      VARCHAR(128)  NULL,
    created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_reading_created (reading_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
