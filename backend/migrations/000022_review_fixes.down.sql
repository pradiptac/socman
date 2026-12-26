ALTER TABLE security.gate_events DISABLE TRIGGER USER;
UPDATE security.gate_events SET flag = 'offline_unknown' WHERE flag = 'offline_other';
ALTER TABLE security.gate_events ENABLE TRIGGER USER;
ALTER TABLE security.gate_events DROP CONSTRAINT gate_events_flag_check,
    ADD CONSTRAINT gate_events_flag_check CHECK (flag IN ('emergency', 'no_answer', 'offline_used', 'offline_revoked', 'offline_closed',
        'offline_blocked', 'offline_expired', 'offline_clock', 'offline_unknown'));
