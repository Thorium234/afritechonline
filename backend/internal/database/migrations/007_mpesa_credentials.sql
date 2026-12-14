-- M-Pesa payment gateway credentials (entered once via browser, stored forever)
CREATE TABLE IF NOT EXISTS mpesa_credentials (
    id              BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    consumer_key    VARCHAR(512) NOT NULL,
    consumer_secret VARCHAR(512) NOT NULL,
    shortcode       VARCHAR(64)  NOT NULL,
    passkey         VARCHAR(512) NOT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
