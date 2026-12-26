-- A guard can send what a colleague recorded without a connection. A supervisor has to see that.
ALTER TABLE security.gate_events DROP CONSTRAINT gate_events_flag_check,
    ADD CONSTRAINT gate_events_flag_check CHECK (flag IN ('emergency', 'no_answer', 'offline_used', 'offline_revoked', 'offline_closed',
        'offline_blocked', 'offline_expired', 'offline_clock', 'offline_unknown', 'offline_other'));
