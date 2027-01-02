-- Shops, wages, fixed deposits and money for one purpose would be lost.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM community.shops) OR EXISTS (SELECT 1 FROM security.helper_wages) OR EXISTS (SELECT 1 FROM finance.fixed_deposits)
        OR EXISTS (SELECT 1 FROM finance.payments WHERE purpose_account_id IS NOT NULL) OR EXISTS (SELECT 1 FROM security.passes WHERE daily_code)
        OR EXISTS (SELECT 1 FROM amenity.booking_events WHERE kind IN ('came', 'stayed_away'))
        OR EXISTS (SELECT 1 FROM finance.journal_lines l JOIN finance.accounts a ON a.id = l.account_id WHERE a.purpose = 'fixed_deposits') THEN
        RAISE EXCEPTION 'there are shops, wages, fixed deposits, advances for one purpose, passes with daily codes or marks of who came that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code = 'amenity.booking.check_in');
DELETE FROM iam.permissions WHERE code = 'amenity.booking.check_in';

DROP VIEW finance.counted_deposit_steps;
DROP TABLE finance.fixed_deposit_steps, finance.fixed_deposits;
DELETE FROM finance.accounts WHERE purpose = 'fixed_deposits';
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit', 'payer_bill', 'payer_payment'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits', 'payers'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'payers' THEN 'asset' WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
ALTER TABLE finance.billing_runs DROP COLUMN from_file;
DROP TRIGGER keep_record ON finance.payments;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payments
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('allocated_minor', 'refunded_minor', 'status');
ALTER TABLE finance.payments DROP COLUMN purpose_account_id;

DROP TABLE community.shop_reports, community.shop_order_lines, community.shop_orders, community.shop_items;
DROP VIEW community.shown_shops;
DROP TABLE community.shops;
ALTER TABLE community.settings DROP COLUMN shops_on;

DROP TABLE security.helper_payments, security.helper_changes, security.helper_days, security.helper_wages;
DROP TABLE security.day_codes;
ALTER TABLE security.credentials DROP CONSTRAINT credentials_daily_check, DROP CONSTRAINT credentials_tenant_id_society_id_id_key, DROP COLUMN daily;
ALTER TABLE security.passes DROP CONSTRAINT passes_daily_check, DROP COLUMN daily_code;

DROP TABLE amenity.pauses;
ALTER TABLE amenity.settings DROP COLUMN pause_since, DROP COLUMN pause_after, DROP COLUMN pause_within_days, DROP COLUMN pause_days;
ALTER TABLE amenity.booking_events DROP CONSTRAINT booking_events_kind_check,
    ADD CONSTRAINT booking_events_kind_check CHECK (kind IN ('requested', 'booked', 'approved', 'declined', 'cancelled', 'lowered'));
ALTER TABLE amenity.bookings DROP CONSTRAINT bookings_missed_check, DROP CONSTRAINT bookings_came_check, DROP COLUMN missed_at, DROP COLUMN came_by, DROP COLUMN came;
ALTER TABLE amenity.places DROP COLUMN check_in;
