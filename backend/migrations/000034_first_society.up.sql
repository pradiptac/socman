-- Pay of staff and the store in the accounts: ADR-0078 and ADR-0079.

-- It changes tables that every request reads. Rather than let everybody wait behind a long report, it gives up and can run again.
SET LOCAL lock_timeout = '10s';

ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits', 'payers', 'fixed_deposits', 'pay', 'pay_owed', 'store', 'store_used'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'payers' THEN 'asset' WHEN 'fixed_deposits' THEN 'asset' WHEN 'store' THEN 'asset' WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability'
    WHEN 'deposits' THEN 'liability' WHEN 'pay_owed' THEN 'liability' WHEN 'opening' THEN 'equity' WHEN 'pay' THEN 'expense' WHEN 'store_used' THEN 'expense'
    ELSE 'income' END);

-- Each has a name of its own, also where a society has made such an account by hand.
DO $$
DECLARE
    x record;
BEGIN
    FOR x IN SELECT * FROM (VALUES
        ('store', 'asset', 'Parts in the store', 1400, 1999),
        ('pay_owed', 'liability', 'Pay owed to staff', 2260, 2999),
        ('pay', 'expense', 'Pay of staff', 5050, 5999),
        ('store_used', 'expense', 'Used from the store', 5350, 5999)) v (purpose, type, name, low, high)
    LOOP
        INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
        SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(x.low, x.high) n
                WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
            CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = lower(x.name))
                THEN x.name || ' (made by itself)' ELSE x.name END, x.type, x.purpose
        FROM finance.books b;
    END LOOP;
END
$$;

ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit', 'payer_bill', 'payer_payment',
    'fixed_deposit', 'payroll', 'payroll_payment', 'store'));
-- Entries that the application proposes for a month of pay or for the store. They can be undone and made again, and the
-- store has one each month. At most one of a kind waits.
DROP INDEX finance.journals_one_per_source;
CREATE UNIQUE INDEX journals_one_per_source ON finance.journals (source_type, source_id)
    WHERE source_type NOT IN ('manual', 'settlement', 'payroll', 'payroll_payment', 'store');
CREATE UNIQUE INDEX journals_one_proposed ON finance.journals (source_type, source_id)
    WHERE source_type IN ('payroll', 'payroll_payment', 'store') AND status = 'draft';
CREATE INDEX journals_of_pay ON finance.journals (source_id) WHERE source_type IN ('payroll', 'payroll_payment');

ALTER TABLE finance.books
    -- Who switched on that the value of the store is in the accounts. Null while it is not.
    ADD COLUMN store_by uuid REFERENCES identity.users(id),
    -- The month that was last worked out by itself.
    ADD COLUMN store_month date CHECK (extract(day FROM store_month) = 1);

-- Who can see whom, as a function. PostgreSQL prepares everything that stands in a rule each time a query starts, and
-- these rules took a millisecond for that even where they are not needed. A function is only entered when they are.
-- Both run with the rights of the caller, and name only people of the tenant of the transaction.
CREATE FUNCTION iam.people_here() RETURNS SETOF uuid
    LANGUAGE plpgsql STABLE ROWS 500 SET plan_cache_mode = force_generic_plan AS $$
DECLARE
    here uuid := platform.current_tenant_id();
BEGIN
    IF here IS NULL THEN
        RETURN;
    END IF;
    RETURN QUERY SELECT m.user_id FROM iam.memberships m WHERE m.tenant_id = here
        UNION ALL SELECT r.user_id FROM resident.residents r WHERE r.tenant_id = here AND r.user_id IS NOT NULL
        UNION ALL SELECT c.user_id FROM procurement.vendor_contacts c WHERE c.tenant_id = here AND c.user_id IS NOT NULL
        UNION ALL SELECT e.user_id FROM hr.employees e WHERE e.tenant_id = here AND e.user_id IS NOT NULL
        UNION ALL SELECT a.requested_by FROM platform.support_access a WHERE a.tenant_id = here
        UNION ALL SELECT f.user_id FROM iam.former_people f WHERE f.tenant_id = here;
END
$$;
COMMENT ON FUNCTION iam.people_here IS 'Every login that the tenant of this transaction may know by name.';
CREATE FUNCTION iam.people_with_access_here() RETURNS SETOF uuid
    LANGUAGE plpgsql STABLE ROWS 500 SET plan_cache_mode = force_generic_plan AS $$
DECLARE
    here uuid := platform.current_tenant_id();
BEGIN
    IF here IS NULL THEN
        RETURN;
    END IF;
    RETURN QUERY SELECT c.user_id FROM iam.user_contexts c WHERE c.tenant_id = here;
END
$$;
COMMENT ON FUNCTION iam.people_with_access_here IS 'Every login that can enter the tenant of this transaction today.';

DROP POLICY tenant_members ON identity.users;
DROP POLICY tenant_residents ON identity.users;
DROP POLICY tenant_vendors ON identity.users;
DROP POLICY tenant_staff ON identity.users;
DROP POLICY tenant_support ON identity.users;
DROP POLICY tenant_former ON identity.users;
CREATE POLICY tenant_people ON identity.users FOR SELECT USING (id IN (SELECT iam.people_here()));
DROP POLICY tenant_people ON communications.push_devices;
CREATE POLICY tenant_people ON communications.push_devices
    USING (platform.is_system_scope() OR user_id IN (SELECT iam.people_with_access_here()));
