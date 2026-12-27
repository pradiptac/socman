DELETE FROM communications.push_devices WHERE service <> 'web';
ALTER TABLE communications.push_devices DROP CONSTRAINT push_devices_endpoint_check, DROP COLUMN service,
    ADD CONSTRAINT push_devices_endpoint_check CHECK (endpoint LIKE 'https://%' AND length(endpoint) <= 2000);
