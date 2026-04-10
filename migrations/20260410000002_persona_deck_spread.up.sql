CREATE TABLE IF NOT EXISTS decks (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    slug        VARCHAR(64)  NOT NULL,
    description TEXT         NULL,
    cover_url   VARCHAR(512) NULL,
    is_default  BOOL         NOT NULL DEFAULT FALSE,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS cards (
    id               BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    deck_id          BIGINT       NOT NULL,
    card_number      INT          NOT NULL,
    arcana           ENUM('major','minor') NOT NULL,
    suit             ENUM('cups','wands','swords','pentacles') NULL,
    rank             VARCHAR(16)  NULL,
    name             VARCHAR(64)  NOT NULL,
    image_url        VARCHAR(512) NOT NULL DEFAULT '',
    keywords_upright JSON         NOT NULL,
    keywords_reversed JSON        NOT NULL,
    meaning_upright  TEXT         NOT NULL,
    meaning_reversed TEXT         NOT NULL,
    created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_deck_card (deck_id, card_number),
    CONSTRAINT fk_cards_deck FOREIGN KEY (deck_id) REFERENCES decks(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS personas (
    id                BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    slug              VARCHAR(64)   NOT NULL,
    name              VARCHAR(64)   NOT NULL,
    avatar_url        VARCHAR(512)  NULL,
    tagline           VARCHAR(256)  NULL,
    description       TEXT          NULL,
    tier              ENUM('free','paid') NOT NULL DEFAULT 'free',
    system_prompt     TEXT          NOT NULL,
    llm_provider_name VARCHAR(64)   NOT NULL,
    llm_model         VARCHAR(128)  NOT NULL,
    llm_temperature   DECIMAL(3,2)  NOT NULL DEFAULT 0.70,
    llm_max_tokens    INT           NOT NULL DEFAULT 2048,
    tts_provider_name VARCHAR(64)   NOT NULL,
    tts_voice_id      VARCHAR(128)  NOT NULL,
    tts_speed         DECIMAL(3,2)  NOT NULL DEFAULT 1.00,
    default_deck_id   BIGINT        NOT NULL,
    sort_order        INT           NOT NULL DEFAULT 0,
    is_published      BOOL          NOT NULL DEFAULT FALSE,
    created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug),
    CONSTRAINT fk_personas_deck FOREIGN KEY (default_deck_id) REFERENCES decks(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS spreads (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(64)  NOT NULL,
    slug       VARCHAR(64)  NOT NULL,
    card_count INT          NOT NULL,
    tier       ENUM('free','paid') NOT NULL DEFAULT 'free',
    positions  JSON         NOT NULL,
    sort_order INT          NOT NULL DEFAULT 0,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
