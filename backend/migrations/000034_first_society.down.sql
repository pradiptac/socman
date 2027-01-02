-- Entries about pay and the store would lose what they are about.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM finance.journals WHERE source_type IN ('payroll', 'payroll_payment', 'store'))
        OR EXISTS (SELECT 1 FROM finance.books WHERE store_by IS NOT NULL) THEN
        RAISE EXCEPTION 'there are entries for pay or for the store that the version before cannot keep';
    END IF;
END
$$;

DROP POLICY tenant_people ON identity.users;
CREATE POLICY tenant_members ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM iam.memberships x WHERE x.user_id = users.id AND x.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_residents ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM resident.residents x WHERE x.user_id = users.id AND x.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_vendors ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM procurement.vendor_contacts x WHERE x.user_id = users.id AND x.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_staff ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM hr.employees x WHERE x.user_id = users.id AND x.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_support ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM platform.support_access x WHERE x.requested_by = users.id AND x.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_former ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM iam.former_people x WHERE x.user_id = users.id AND x.tenant_id = platform.current_tenant_id()));
DROP POLICY tenant_people ON communications.push_devices;
CREATE POLICY tenant_people ON communications.push_devices
    USING (platform.is_system_scope() OR EXISTS (SELECT 1 FROM iam.user_contexts c
        WHERE c.user_id = push_devices.user_id AND c.tenant_id = platform.current_tenant_id()));
DROP FUNCTION iam.people_here(), iam.people_with_access_here();

ALTER TABLE finance.books DROP COLUMN store_by, DROP COLUMN store_month;
DROP INDEX finance.journals_of_pay, finance.journals_one_proposed, finance.journals_one_per_source;
CREATE UNIQUE INDEX journals_one_per_source ON finance.journals (source_type, source_id) WHERE source_type NOT IN ('manual', 'settlement');
-- The accounts stay as ordinary ones: a budget, a charge or an entry by hand can use them already.
UPDATE finance.accounts SET purpose = NULL WHERE purpose IN ('pay', 'pay_owed', 'store', 'store_used');
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit', 'payer_bill', 'payer_payment',
    'fixed_deposit'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits', 'payers', 'fixed_deposits'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'payers' THEN 'asset' WHEN 'fixed_deposits' THEN 'asset' WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability'
    WHEN 'opening' THEN 'equity' ELSE 'income' END);
