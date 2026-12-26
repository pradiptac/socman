-- What a unit paid for a booking stays in the books, so this only works as long as nobody was billed for one.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM finance.invoice_lines WHERE booking_id IS NOT NULL) OR EXISTS (SELECT 1 FROM finance.deposits WHERE booking_id IS NOT NULL) THEN
        RAISE EXCEPTION 'the books hold bookings that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND (p.code LIKE 'amenity.%' OR p.code = 'maintenance.ticket.oversee');
DELETE FROM iam.permissions WHERE code LIKE 'amenity.%' OR code = 'maintenance.ticket.oversee';

DROP VIEW hr.on_leave;
DROP INDEX maintenance.tickets_by_assignee;
ALTER TABLE maintenance.sla_events DISABLE TRIGGER append_only;
DELETE FROM maintenance.sla_events WHERE kind IN ('reply_manager', 'resolve_manager', 'resolve_committee');
ALTER TABLE maintenance.sla_events ENABLE TRIGGER append_only;
ALTER TABLE maintenance.sla_events DROP CONSTRAINT sla_events_kind_check,
    ADD CONSTRAINT sla_events_kind_check CHECK (kind IN ('reply_soon', 'reply_missed', 'resolve_soon', 'resolve_missed'));
ALTER TABLE maintenance.sla_policies DROP COLUMN manager_amount, DROP COLUMN manager_unit, DROP COLUMN committee_amount, DROP COLUMN committee_unit;
ALTER TABLE maintenance.settings DROP COLUMN auto_assign;

DROP VIEW amenity.accounts_in_use, finance.late_units, finance.booking_deposits, finance.billed_bookings;
ALTER TABLE finance.deposits DROP COLUMN booking_id;
ALTER TABLE finance.invoice_lines DROP CONSTRAINT invoice_lines_booking_check, DROP COLUMN booking_id, DROP CONSTRAINT invoice_lines_kind_check,
    ADD CONSTRAINT invoice_lines_kind_check CHECK (kind IN ('charge', 'tax', 'late_fee', 'extra'));
DROP VIEW amenity.charges, amenity.booking_owners;
DROP TABLE amenity.booking_events, amenity.booking_items, amenity.bookings, amenity.closures, amenity.extras, amenity.prices, amenity.hours,
    amenity.places, amenity.settings;
DROP SCHEMA amenity;
