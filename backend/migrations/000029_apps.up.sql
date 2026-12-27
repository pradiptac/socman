-- Messages for the apps from the stores. Google and Apple bring them, and know a phone by a token instead of an
-- address. See ADR-0059.
ALTER TABLE communications.push_devices ADD COLUMN service text NOT NULL DEFAULT 'web' CHECK (service IN ('web', 'fcm', 'apns')),
    DROP CONSTRAINT push_devices_endpoint_check,
    ADD CONSTRAINT push_devices_endpoint_check CHECK (length(endpoint) <= 2000 AND CASE service
        WHEN 'web' THEN endpoint LIKE 'https://%'
        ELSE endpoint ~ '^[A-Za-z0-9:_-]+$' END);
