-- A reduced bill would be owed in full again, and its entry would stay.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM finance.corrections WHERE kind = 'payer_credit') THEN
        RAISE EXCEPTION 'there are reductions of bills for others that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code = 'society.problem.manage');
DELETE FROM iam.authorization_policies WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code = 'society.problem.manage');
DELETE FROM iam.permissions WHERE code = 'society.problem.manage';

DROP TABLE identity.data_copies, finance.payer_links, finance.payer_correction_lines, platform.setup_skips, platform.problem_reports;

ALTER TABLE finance.corrections
    DROP CONSTRAINT corrections_kind_check,
    DROP CONSTRAINT corrections_subject_fits,
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal', 'credit_note', 'discount', 'deposit',
        'deposit_return', 'deposit_keep', 'payer_bill', 'payer_payment')),
    ADD CONSTRAINT corrections_subject_fits CHECK (CASE
        WHEN kind IN ('invoice', 'credit_note', 'discount') THEN invoice_id
        WHEN kind LIKE 'deposit%' THEN deposit_id
        WHEN kind = 'expense' THEN expense_id
        WHEN kind = 'journal' THEN journal_id
        WHEN kind = 'payer_bill' THEN payer_bill_id
        WHEN kind = 'payer_payment' THEN payer_payment_id
        ELSE payment_id END IS NOT NULL);
ALTER TABLE finance.payer_bill_lines DROP CONSTRAINT payer_bill_lines_in_book;

DROP TRIGGER keep_record ON finance.payer_bills;
DROP INDEX finance.payer_bills_open;
ALTER TABLE finance.payer_bills DROP COLUMN open_minor;
ALTER TABLE finance.payer_bills DROP COLUMN credited_minor;
ALTER TABLE finance.payer_bills ADD COLUMN open_minor bigint GENERATED ALWAYS AS (total_minor - paid_minor) STORED;
CREATE INDEX payer_bills_open ON finance.payer_bills (book_id, due_on) WHERE status = 'published' AND open_minor > 0;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payer_bills FOR EACH ROW
    EXECUTE FUNCTION finance.keep_record('paid_minor', 'status', 'open_minor', 'label');

DROP INDEX maintenance.ticket_updates_by_person;
