-- Router onboarding and last-seen tracking
ALTER TABLE routers
    ADD COLUMN last_online_at DATETIME NULL,
    ADD COLUMN onboard_token VARCHAR(64) NULL,
    ADD COLUMN onboarded_at DATETIME NULL;

CREATE UNIQUE INDEX uq_routers_onboard_token ON routers (onboard_token);
