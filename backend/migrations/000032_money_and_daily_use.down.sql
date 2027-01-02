-- Bills of others, their payments and the steps of prices would be lost, and visits that nobody entered cannot be kept.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM finance.payers) OR EXISTS (SELECT 1 FROM finance.charges WHERE method = 'per_parking') OR EXISTS (SELECT 1 FROM finance.charge_steps)
        OR EXISTS (SELECT 1 FROM finance.budget_months) OR EXISTS (SELECT 1 FROM amenity.place_groups) OR EXISTS (SELECT 1 FROM security.visits WHERE kind = 'scan')
        OR EXISTS (SELECT 1 FROM finance.journal_lines l JOIN finance.accounts a ON a.id = l.account_id WHERE a.purpose = 'payers') THEN
        RAISE EXCEPTION 'there are bills of others, prices in steps, groups of places or visitors who asked that the version before cannot keep';
    END IF;
END
$$;

DROP TABLE identity.start_pages;
ALTER TABLE security.gate_events DROP CONSTRAINT gate_events_made_by,
    ADD CONSTRAINT gate_events_made_by CHECK (num_nonnulls(actor_id, reader_id) = 1);
ALTER TABLE security.visits DROP CONSTRAINT visits_made_by, DROP CONSTRAINT visits_asks_home, DROP CONSTRAINT visits_kind_check,
    ADD CONSTRAINT visits_kind_check CHECK (kind IN ('pass', 'walk_in', 'helper', 'override', 'society')),
    ADD CONSTRAINT visits_check2 CHECK (kind <> 'walk_in' OR unit_id IS NOT NULL AND answer_by IS NOT NULL),
    ADD CONSTRAINT visits_made_by CHECK (num_nonnulls(created_by, reader_id) = 1);
ALTER TABLE security.gates DROP COLUMN ask_hash;
DROP TABLE maintenance.skills;
DROP TABLE amenity.waiting;
ALTER TABLE amenity.places DROP COLUMN group_id;
DROP TABLE amenity.place_groups;

DROP INDEX finance.corrections_one_open;
ALTER TABLE finance.corrections DROP CONSTRAINT corrections_kind_check, DROP CONSTRAINT corrections_one_subject, DROP CONSTRAINT corrections_subject_fits,
    DROP COLUMN payer_bill_id, DROP COLUMN payer_payment_id,
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal', 'credit_note', 'discount', 'deposit',
        'deposit_return', 'deposit_keep')),
    ADD CONSTRAINT corrections_one_subject CHECK (num_nonnulls(invoice_id, payment_id, expense_id, journal_id, deposit_id) = 1),
    ADD CONSTRAINT corrections_subject_fits CHECK (CASE
        WHEN kind IN ('invoice', 'credit_note', 'discount') THEN invoice_id
        WHEN kind LIKE 'deposit%' THEN deposit_id
        WHEN kind = 'expense' THEN expense_id
        WHEN kind = 'journal' THEN journal_id
        ELSE payment_id END IS NOT NULL);
CREATE UNIQUE INDEX corrections_one_open ON finance.corrections
    ((COALESCE(invoice_id, payment_id, expense_id, journal_id, deposit_id))) WHERE status = 'pending';
DROP TABLE finance.payer_payments, finance.payer_bill_lines, finance.payer_bills, finance.payer_runs, finance.payer_dues, finance.payers;
DELETE FROM finance.accounts WHERE purpose = 'payers';
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit'));
DELETE FROM finance.counters WHERE kind IN ('payer_bill', 'payer_payment');
ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction',
    'club_bill', 'club_receipt', 'contract', 'requisition', 'purchase_order', 'deposit'));

DROP TABLE finance.budget_months;
ALTER TABLE finance.budgets DROP CONSTRAINT budgets_tenant_id_fiscal_year_id_account_id_key;
DROP TABLE finance.charge_steps;
ALTER TABLE finance.charges DROP CONSTRAINT charges_method_check;
ALTER TABLE finance.charges ADD CONSTRAINT charges_method_check CHECK (method IN ('per_unit', 'per_sq_m', 'per_sq_ft', 'by_unit', 'by_meter'));
