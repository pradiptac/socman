-- Gaps in the office: charges for some homes, bill numbers with letters, rental agreements, requests in more
-- detail, and what the spare parts are worth. See ADR-0065 to ADR-0067.

-- A charge for all homes, or only for those in some buildings or used in some way.
ALTER TABLE finance.charges
    ADD COLUMN occupancy text[] CHECK (cardinality(occupancy) > 0 AND occupancy <@ ARRAY['owner_occupied', 'rented', 'commercial', 'vacant']);

CREATE TABLE finance.charge_buildings (
    charge_id uuid NOT NULL,
    building_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    PRIMARY KEY (charge_id, building_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, charge_id) REFERENCES finance.charges (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id)
);

-- What stands before the number of a bill. A bill keeps what it was sent with.
ALTER TABLE finance.books ADD COLUMN bill_prefix text NOT NULL DEFAULT '' CHECK (bill_prefix ~ '^([A-Z0-9][A-Z0-9/-]{0,11})?$' AND bill_prefix !~ '[0-9]$');
ALTER TABLE finance.invoices ADD COLUMN prefix text NOT NULL DEFAULT '';
ALTER TABLE finance.invoices ADD COLUMN label text GENERATED ALWAYS AS (prefix || number::text) STORED;
DROP TRIGGER keep_record ON finance.invoices;
-- "open_minor" and "label" are worked out by the database, which happens after this trigger.
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.invoices FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'paid_minor', 'status', 'credited_minor', 'credited_late_fee_minor', 'open_minor', 'label');
CREATE OR REPLACE VIEW finance.billed_bookings WITH (security_invoker = true) AS
SELECT l.booking_id, i.id AS invoice_id, i.number AS invoice_number, i.label AS invoice_label
FROM finance.invoice_lines l JOIN finance.invoices i ON i.id = l.invoice_id WHERE l.booking_id IS NOT NULL;

-- The payment that made the application propose to take a late fee off. If it no longer counts, neither does the proposal.
ALTER TABLE finance.corrections ADD COLUMN prompted_by uuid,
    ADD FOREIGN KEY (tenant_id, book_id, prompted_by) REFERENCES finance.payments (tenant_id, book_id, id);

-- What a home was let for, and until when. The file is the signed agreement.
CREATE TABLE property.rental_agreements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    occupancy_id uuid NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    note text CHECK (length(note) <= 500),
    file_id uuid,
    -- Entered by mistake. It stays for the office, but nobody else sees it and nobody is reminded.
    removed_at timestamptz,
    removed_by uuid REFERENCES identity.users(id),
    removed_reason text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, occupancy_id) REFERENCES property.occupancies (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id),
    CHECK (ends_on > starts_on),
    CHECK (num_nonnulls(removed_at, removed_by, removed_reason) IN (0, 3))
);
CREATE INDEX rental_agreements_by_unit ON property.rental_agreements (unit_id, starts_on DESC);
CREATE UNIQUE INDEX rental_agreements_once ON property.rental_agreements (occupancy_id, starts_on, ends_on) WHERE removed_at IS NULL;
CREATE INDEX rental_agreements_by_end ON property.rental_agreements (society_id, ends_on, id) WHERE removed_at IS NULL;

-- Who may read an agreement as their own: whoever owns the home now, as long as it ended in their time or still runs, and the main contact of the household that
-- it is about, as long as they live there.
CREATE VIEW property.rental_agreement_readers WITH (security_invoker = true) AS
SELECT a.id AS agreement_id, o.user_id FROM property.rental_agreements a
JOIN property.unit_owners o ON o.unit_id = a.unit_id AND o.since < a.ends_on
WHERE a.removed_at IS NULL AND o.user_id IS NOT NULL
UNION
SELECT a.id, r.user_id FROM property.rental_agreements a
JOIN platform.societies s ON s.id = a.society_id
JOIN property.household_members h ON h.occupancy_id = a.occupancy_id AND h.relationship = 'primary'
    AND h.valid_from <= (now() AT TIME ZONE s.timezone)::date AND (h.valid_until IS NULL OR h.valid_until > (now() AT TIME ZONE s.timezone)::date)
JOIN resident.residents r ON r.id = h.resident_id
WHERE a.removed_at IS NULL AND r.user_id IS NOT NULL;

-- A kind of request in more detail, such as "blocked drain" for plumbing.
CREATE TABLE maintenance.subcategories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    category_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, category_id, id),
    FOREIGN KEY (tenant_id, society_id, category_id) REFERENCES maintenance.categories (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX subcategories_one_per_name ON maintenance.subcategories (category_id, lower(name));

ALTER TABLE maintenance.tickets ADD COLUMN subcategory_id uuid,
    ADD CONSTRAINT tickets_subcategory_fkey FOREIGN KEY (tenant_id, society_id, category_id, subcategory_id)
        REFERENCES maintenance.subcategories (tenant_id, society_id, category_id, id);
DROP VIEW maintenance.ticket_details;
CREATE VIEW maintenance.ticket_details WITH (security_invoker = true) AS
SELECT t.*, c.name AS category_name, d.name AS department_name, u.code AS unit_code, a.code AS asset_code, a.name AS asset_name,
    w.display_name AS assignee_name, b.display_name AS created_by_name, s.name AS subcategory_name
FROM maintenance.tickets t
JOIN maintenance.categories c ON c.id = t.category_id
LEFT JOIN maintenance.subcategories s ON s.id = t.subcategory_id
LEFT JOIN organization.departments d ON d.id = t.department_id
LEFT JOIN property.units u ON u.id = t.unit_id
LEFT JOIN maintenance.assets a ON a.id = t.asset_id
LEFT JOIN identity.users w ON w.id = t.assignee_id
LEFT JOIN identity.users b ON b.id = t.created_by;
GRANT SELECT ON maintenance.ticket_details, property.rental_agreement_readers TO communityos_app;

-- What one piece, metre or litre costs. For information: the accounts do not use it.
ALTER TABLE maintenance.spare_parts ADD COLUMN price_minor bigint CHECK (price_minor BETWEEN 1 AND 100000000000);

GRANT SELECT, INSERT, DELETE ON finance.charge_buildings TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON property.rental_agreements, maintenance.subcategories TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['finance.charge_buildings', 'property.rental_agreements', 'maintenance.subcategories']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('property.agreement.view', true, false, 'core', false, 'See rental agreements'),
    ('property.agreement.manage', false, false, 'core', false, 'Enter rental agreements');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'own', '{property.agreement.view}'::text[]),
    ('society_admin', 'any', '{property.agreement.view,property.agreement.manage}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
