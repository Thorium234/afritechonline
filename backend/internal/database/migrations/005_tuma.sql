-- Tuma payment gateway credentials (entered once via browser, stored forever)
CREATE TABLE IF NOT EXISTS tuma_credentials (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    business_email VARCHAR(254) NOT NULL,
    api_key       VARCHAR(512) NOT NULL,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Allow TUMA as a payment method
ALTER TABLE payments
    MODIFY COLUMN method ENUM('MANUAL','MPESA','CARD','OTHER','TUMA') NOT NULL DEFAULT 'MANUAL';