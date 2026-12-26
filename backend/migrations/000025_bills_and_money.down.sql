-- Records of the books are never thrown away, so this only works as long as nobody has used the new parts.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM finance.deposits) OR EXISTS (SELECT 1 FROM finance.invoices WHERE credited_minor > 0)
        OR EXISTS (SELECT 1 FROM finance.corrections WHERE kind IN ('credit_note', 'discount'))
        OR EXISTS (SELECT 1 FROM procurement.vendor_payments WHERE withheld_minor > 0)
        OR EXISTS (SELECT 1 FROM finance.charges WHERE method = 'by_meter')
        OR EXISTS (SELECT 1 FROM finance.expenses WHERE status NOT IN ('paid', 'reversed')) THEN
        RAISE EXCEPTION 'the books hold records that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code IN ('finance.payment.report', 'finance.meter.record');
DELETE FROM iam.permissions WHERE code IN ('finance.payment.report', 'finance.meter.record');

DROP TABLE finance.bank_line_entries, finance.bank_lines, finance.bank_statements;
ALTER TABLE procurement.vendor_payments DROP COLUMN withheld_tax_id, DROP COLUMN withheld_minor;
UPDATE finance.taxes SET status = 'closed' WHERE kind = 'withheld';
ALTER TABLE finance.taxes DROP COLUMN kind;
ALTER TABLE finance.invoice_lines DROP COLUMN reading_id, DROP COLUMN tax_id;
ALTER TABLE finance.charges DROP COLUMN meter_id, DROP CONSTRAINT charges_method_check,
    ADD CONSTRAINT charges_method_check CHECK (method IN ('per_unit', 'per_sq_m', 'per_sq_ft', 'by_unit'));
DROP TABLE finance.meter_readings, finance.meters, finance.payment_claims, finance.correction_lines;

ALTER TABLE finance.billing_runs DROP COLUMN occupancy_id, DROP COLUMN moved;
ALTER TABLE finance.expenses DROP CONSTRAINT expenses_status_check,
    ADD CONSTRAINT expenses_status_check CHECK (status IN ('paid', 'reversed'));
DROP INDEX finance.corrections_by_invoice;
ALTER TABLE finance.corrections DROP CONSTRAINT corrections_kind_check, DROP CONSTRAINT corrections_one_subject,
    DROP CONSTRAINT corrections_subject_fits, DROP CONSTRAINT corrections_money_leaves, DROP CONSTRAINT corrections_kept_as,
    DROP CONSTRAINT corrections_limit_check, DROP CONSTRAINT corrections_two_people,
    DROP COLUMN deposit_id, DROP COLUMN account_id, DROP COLUMN within_limit;
ALTER TABLE finance.corrections
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal')),
    ADD CONSTRAINT corrections_check CHECK (num_nonnulls(invoice_id, payment_id, expense_id, journal_id) = 1),
    ADD CONSTRAINT corrections_check1 CHECK (CASE kind WHEN 'invoice' THEN invoice_id WHEN 'expense' THEN expense_id WHEN 'journal' THEN journal_id
        ELSE payment_id END IS NOT NULL),
    ADD CONSTRAINT corrections_check2 CHECK ((kind = 'refund') = (money_account_id IS NOT NULL)),
    ADD CONSTRAINT corrections_check5 CHECK (status <> 'approved' OR decided_by <> requested_by);
CREATE UNIQUE INDEX corrections_one_open ON finance.corrections
    ((COALESCE(invoice_id, payment_id, expense_id, journal_id))) WHERE status = 'pending';
DROP VIEW finance.deposit_readers;
DROP TABLE finance.deposits;

-- The account stays, like any other, once something was posted to it.
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
DELETE FROM finance.accounts a WHERE a.purpose = 'deposits' AND a.code <> '2300'
    AND NOT EXISTS (SELECT 1 FROM finance.journal_lines l WHERE l.account_id = a.id)
    AND NOT EXISTS (SELECT 1 FROM finance.budgets g WHERE g.account_id = a.id);
UPDATE finance.accounts SET purpose = NULL WHERE purpose = 'deposits';
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment'));
DELETE FROM finance.counters WHERE kind = 'deposit';
ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction',
    'club_bill', 'club_receipt', 'contract', 'requisition', 'purchase_order'));

ALTER TABLE finance.invoice_lines DROP CONSTRAINT invoice_lines_tenant_id_book_id_id_key;
CREATE OR REPLACE VIEW finance.invoice_readers WITH (security_invoker = true) AS
SELECT i.id AS invoice_id, o.user_id FROM finance.invoices i
CROSS JOIN LATERAL (SELECT x.user_id, x.since FROM property.unit_owners x WHERE x.unit_id = i.unit_id OFFSET 0) o
WHERE o.user_id IS NOT NULL AND i.status <> 'draft'
    AND (i.issue_on >= o.since OR i.status = 'published' AND i.paid_minor < i.total_minor);
DROP INDEX finance.invoices_open;
DROP TRIGGER keep_record ON finance.invoices;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.invoices
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('paid_minor', 'status');
ALTER TABLE finance.invoices DROP COLUMN open_minor, DROP CONSTRAINT invoices_not_overpaid, DROP CONSTRAINT invoices_credited_check;
ALTER TABLE finance.invoices DROP COLUMN credited_minor, DROP COLUMN credited_late_fee_minor,
    ADD CONSTRAINT invoices_not_overpaid CHECK (paid_minor BETWEEN 0 AND total_minor);
CREATE INDEX invoices_open ON finance.invoices (book_id, due_on) WHERE status = 'published' AND paid_minor < total_minor;
ALTER TABLE finance.books DROP COLUMN upi_id, DROP COLUMN upi_name, DROP COLUMN auto_bill_day, DROP COLUMN auto_bill_by, DROP COLUMN auto_billed_month,
    DROP COLUMN move_in_minor, DROP COLUMN move_out_minor, DROP COLUMN move_account_id, DROP COLUMN logo_file_id,
    DROP COLUMN bill_colour, DROP COLUMN bill_footer;
