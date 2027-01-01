-- Agreements would be lost, bills would change their number, and charges for some homes would go to all.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM property.rental_agreements) OR EXISTS (SELECT 1 FROM finance.invoices WHERE prefix <> '')
        OR EXISTS (SELECT 1 FROM finance.charge_buildings) OR EXISTS (SELECT 1 FROM finance.charges WHERE occupancy IS NOT NULL) THEN
        RAISE EXCEPTION 'there are agreements, bills or charges that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code LIKE 'property.agreement.%';
DELETE FROM iam.permissions WHERE code LIKE 'property.agreement.%';

ALTER TABLE maintenance.spare_parts DROP COLUMN price_minor;
DROP VIEW maintenance.ticket_details;
ALTER TABLE maintenance.tickets DROP COLUMN subcategory_id;
CREATE VIEW maintenance.ticket_details WITH (security_invoker = true) AS
SELECT t.*, c.name AS category_name, d.name AS department_name, u.code AS unit_code, a.code AS asset_code, a.name AS asset_name,
    w.display_name AS assignee_name, b.display_name AS created_by_name
FROM maintenance.tickets t
JOIN maintenance.categories c ON c.id = t.category_id
LEFT JOIN organization.departments d ON d.id = t.department_id
LEFT JOIN property.units u ON u.id = t.unit_id
LEFT JOIN maintenance.assets a ON a.id = t.asset_id
LEFT JOIN identity.users w ON w.id = t.assignee_id
LEFT JOIN identity.users b ON b.id = t.created_by;
GRANT SELECT ON maintenance.ticket_details TO communityos_app;
DROP TABLE maintenance.subcategories;
DROP VIEW property.rental_agreement_readers;
DROP TABLE property.rental_agreements;

DROP VIEW finance.billed_bookings CASCADE;
CREATE VIEW finance.billed_bookings WITH (security_invoker = true) AS
SELECT l.booking_id, i.id AS invoice_id, i.number AS invoice_number
FROM finance.invoice_lines l JOIN finance.invoices i ON i.id = l.invoice_id WHERE l.booking_id IS NOT NULL;
CREATE VIEW amenity.accounts_in_use WITH (security_invoker = true) AS
SELECT account_id FROM amenity.places WHERE account_id IS NOT NULL AND status = 'active'
UNION
SELECT b.account_id FROM amenity.bookings b WHERE b.price_minor > 0 AND (b.status IN ('requested', 'booked') OR b.charge_minor > 0)
    AND NOT EXISTS (SELECT 1 FROM finance.billed_bookings x WHERE x.booking_id = b.id);
GRANT SELECT ON finance.billed_bookings, amenity.accounts_in_use TO communityos_app;

ALTER TABLE finance.corrections DROP COLUMN prompted_by;
DROP TRIGGER keep_record ON finance.invoices;
ALTER TABLE finance.invoices DROP COLUMN label, DROP COLUMN prefix;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.invoices FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'paid_minor', 'status', 'credited_minor', 'credited_late_fee_minor', 'open_minor');
ALTER TABLE finance.books DROP COLUMN bill_prefix;
DROP TABLE finance.charge_buildings;
ALTER TABLE finance.charges DROP COLUMN occupancy;
