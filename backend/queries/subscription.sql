-- name: ListModules :many
SELECT * FROM platform.modules ORDER BY position;

-- name: ListSubscriptionPlans :many
SELECT sqlc.embed(p), ARRAY(SELECT x.module FROM platform.plan_modules x JOIN platform.modules m ON m.code = x.module
    WHERE x.plan_id = p.id ORDER BY m.position)::text[] AS modules
FROM platform.subscription_plans p ORDER BY p.position;

-- name: LockSubscriptionPlan :one
SELECT * FROM platform.subscription_plans WHERE id = @id FOR UPDATE;

-- name: ListPlanModules :many
SELECT module FROM platform.plan_modules WHERE plan_id = @plan_id ORDER BY module;

-- name: UpdateSubscriptionPlan :execrows
UPDATE platform.subscription_plans SET name = @name, description = @description, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version;

-- name: RemovePlanModules :exec
DELETE FROM platform.plan_modules WHERE plan_id = @plan_id AND module <> ALL (@modules::text[]);

-- name: AddPlanModules :exec
INSERT INTO platform.plan_modules (plan_id, module) SELECT @plan_id, unnest(@modules::text[]) ON CONFLICT DO NOTHING;

-- name: ListCurrentPrices :many
SELECT * FROM platform.current_prices ORDER BY currency, term;

-- name: GetCurrentPrice :one
SELECT * FROM platform.current_prices WHERE plan_id = @plan_id AND currency = @currency AND term = @term;

-- name: GetPrice :one
SELECT * FROM platform.plan_prices WHERE id = @id;

-- name: AddPrice :exec
INSERT INTO platform.plan_prices (plan_id, currency, term, unit_minor, minimum_minor, created_by)
VALUES (@plan_id, @currency, @term, @unit_minor, @minimum_minor, @created_by);

-- name: GetBillingSettings :one
SELECT * FROM platform.billing_settings;

-- name: UpdateBillingSettings :execrows
UPDATE platform.billing_settings SET seller_name = @seller_name::text, seller_address = @seller_address::text, how_to_pay = @how_to_pay::text,
    trial_days = @trial_days, pay_within_days = @pay_within_days, grace_days = @grace_days, number_prefix = @number_prefix,
    version = version + 1, updated_at = now()
WHERE version = @version;

-- name: TakeInvoiceNumber :one
-- The row stays locked until the invoice is stored, so no number is left out.
UPDATE platform.billing_settings SET next_number = next_number + 1
RETURNING (number_prefix || lpad((next_number - 1)::text, GREATEST(6, length((next_number - 1)::text)), '0'))::text AS number;

-- name: GetSubscriptionOf :one
SELECT sqlc.embed(b), t.name AS tenant_name, t.tenant_type, t.status AS tenant_status, t.timezone, t.default_currency,
    t.reseller_id, r.name AS reseller_name, p.name AS plan_name, n.name AS next_plan_name
FROM platform.subscriptions b
JOIN platform.tenants t ON t.id = b.tenant_id
LEFT JOIN platform.tenants r ON r.id = t.reseller_id
LEFT JOIN platform.subscription_plans p ON p.id = b.plan_id
LEFT JOIN platform.subscription_plans n ON n.id = b.next_plan_id
WHERE b.tenant_id = @tenant_id;

-- name: LockSubscription :one
SELECT * FROM platform.subscriptions WHERE tenant_id = @tenant_id FOR UPDATE;

-- name: SaveSubscription :exec
UPDATE platform.subscriptions SET status = @status, trial_ends_on = @trial_ends_on, plan_id = @plan_id, term = @term, price_id = @price_id,
    anchor_on = @anchor_on, period_starts_on = @period_starts_on, period_ends_on = @period_ends_on, months_checked = @months_checked,
    next_plan_id = @next_plan_id, next_term = @next_term, grace_ends_on = @grace_ends_on, suspended_on = @suspended_on,
    checked_on = @checked_on, version = @version, updated_at = now()
WHERE tenant_id = @tenant_id;

-- name: ListUncheckedSubscriptions :many
-- Accounts where a new day has begun.
SELECT b.tenant_id FROM platform.subscriptions b JOIN platform.tenants t ON t.id = b.tenant_id AND t.status <> 'closed'
WHERE b.checked_on IS NULL OR b.checked_on < (now() AT TIME ZONE t.timezone)::date
ORDER BY b.checked_on NULLS FIRST LIMIT @row_limit;

-- name: MarkSubscriptionChecked :exec
UPDATE platform.subscriptions b SET checked_on = (now() AT TIME ZONE t.timezone)::date
FROM platform.tenants t WHERE t.id = b.tenant_id AND b.tenant_id = @tenant_id;

-- name: ListSubscriptionsOnPlan :many
SELECT tenant_id FROM platform.subscriptions WHERE plan_id = @plan_id AND status IN ('active', 'grace', 'suspended');

-- name: ListEntitlements :many
SELECT m.code, m.name, m.description, m.always, COALESCE(e.access, 'none')::text AS access
FROM platform.modules m LEFT JOIN platform.subscription_entitlements e ON e.module = m.code AND e.tenant_id = @tenant_id
ORDER BY m.position;

-- name: GiveParts :exec
INSERT INTO platform.subscription_entitlements (tenant_id, module, access) SELECT @tenant_id, unnest(@modules::text[]), 'full'
ON CONFLICT (tenant_id, module) DO UPDATE SET access = 'full', since = now() WHERE subscription_entitlements.access <> 'full';

-- name: CloseParts :exec
-- What was used stays readable.
UPDATE platform.subscription_entitlements e SET access = 'read', since = now()
WHERE e.tenant_id = @tenant_id AND e.access = 'full' AND e.module <> ALL (@modules::text[]) AND platform.has_records(e.tenant_id, e.module);

-- name: DropParts :exec
DELETE FROM platform.subscription_entitlements e
WHERE e.tenant_id = @tenant_id AND e.access = 'full' AND e.module <> ALL (@modules::text[]);

-- name: CountUsage :exec
-- Once a day. Whoever comes second finds the count of the day.
INSERT INTO platform.usage_counters (tenant_id, society_id, day, units, stored_bytes)
SELECT s.tenant_id, s.id, @day, (SELECT count(*) FROM property.units u WHERE u.society_id = s.id AND u.status = 'active'),
    (SELECT COALESCE(sum(f.size_bytes), 0) FROM documents.files f WHERE f.society_id = s.id)
FROM platform.societies s WHERE s.tenant_id = @tenant_id AND s.status <> 'archived'
ON CONFLICT (society_id, day) DO NOTHING;

-- name: HasUnits :one
SELECT EXISTS (SELECT 1 FROM property.units u JOIN platform.societies s ON s.id = u.society_id AND s.status <> 'archived'
    WHERE u.tenant_id = @tenant_id AND u.status = 'active');

-- name: ListUsageBySociety :many
-- What was counted last, for societies that are in use.
SELECT DISTINCT ON (u.society_id) u.society_id, s.name AS society_name, u.day, u.units, u.stored_bytes
FROM platform.usage_counters u JOIN platform.societies s ON s.id = u.society_id AND s.status <> 'archived'
WHERE u.tenant_id = @tenant_id
ORDER BY u.society_id, u.day DESC;

-- name: ListUsageByMonth :many
-- The highest number of units on any day of a month.
SELECT date_trunc('month', d.day)::date AS month, max(d.units)::bigint AS units, max(d.stored_bytes)::bigint AS stored_bytes
FROM (SELECT u.day, sum(u.units) AS units, sum(u.stored_bytes) AS stored_bytes FROM platform.usage_counters u
    WHERE u.tenant_id = @tenant_id GROUP BY u.day) d
GROUP BY 1 ORDER BY 1 DESC LIMIT 12;

-- name: ListBillable :many
-- What was counted on a day, and what other invoices for the period already ask for each month. An invoice that
-- was cancelled without another in its place still counts: the customer was let off.
SELECT u.society_id, s.name AS society_name, u.units, COALESCE((
    SELECT sum(l.monthly_minor) FROM platform.subscription_invoice_lines l JOIN platform.subscription_invoices i ON i.id = l.invoice_id
    WHERE l.customer_id = u.tenant_id AND l.society_id = u.society_id AND i.period_starts_on = @period_starts_on AND NOT i.replaced), 0)::bigint AS billed_minor
FROM platform.usage_counters u JOIN platform.societies s ON s.id = u.society_id
WHERE u.tenant_id = @customer_id AND u.day = @day AND u.units > 0
ORDER BY lower(s.name), s.id;

-- name: AddSubscriptionInvoice :one
INSERT INTO platform.subscription_invoices (tenant_id, customer_id, number, kind, currency, payer_name, customer_name, plan_name, seller_name,
    seller_address, how_to_pay, price_id, term, period_starts_on, covers_from, covers_until, months, days, issued_on, due_on, replaces_id)
VALUES (@tenant_id, @customer_id, @number, @kind, @currency, @payer_name, @customer_name, @plan_name, @seller_name,
    @seller_address, @how_to_pay, @price_id, @term, @period_starts_on, @covers_from, @covers_until, @months, @days, @issued_on, @due_on, @replaces_id)
RETURNING id;

-- name: AddSubscriptionInvoiceLine :exec
INSERT INTO platform.subscription_invoice_lines (invoice_id, tenant_id, customer_id, society_id, society_name, counted_on, units, unit_minor,
    minimum_minor, billed_minor, monthly_minor, months, days, of_days, amount_minor)
VALUES (@invoice_id, @tenant_id, @customer_id, @society_id, @society_name, @counted_on, @units, @unit_minor,
    @minimum_minor, @billed_minor, @monthly_minor, @months, @days, @of_days, @amount_minor);

-- name: ListSubscriptionInvoices :many
-- For the platform all, those of one payer or those for one customer.
SELECT * FROM platform.subscription_bills i
WHERE (sqlc.narg('payer_id')::uuid IS NULL OR i.tenant_id = sqlc.narg('payer_id')::uuid)
    AND (sqlc.narg('customer_id')::uuid IS NULL OR i.customer_id = sqlc.narg('customer_id')::uuid)
    AND (NOT @only_open::boolean OR i.open_minor > 0)
    AND (i.created_at, i.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY i.created_at DESC, i.id DESC LIMIT @row_limit;

-- name: GetSubscriptionInvoice :one
SELECT * FROM platform.subscription_bills WHERE id = @id;

-- name: LockSubscriptionInvoice :one
SELECT * FROM platform.subscription_invoices WHERE id = @id FOR UPDATE;

-- name: ListSubscriptionInvoiceLines :many
SELECT * FROM platform.subscription_invoice_lines WHERE invoice_id = @invoice_id ORDER BY lower(society_name), society_id;

-- name: ListSubscriptionInvoicePayments :many
SELECT p.received_on, p.reference, a.amount_minor
FROM platform.subscription_allocations a JOIN platform.subscription_payments p ON p.id = a.payment_id
WHERE a.invoice_id = @invoice_id AND p.cancelled_at IS NULL ORDER BY p.received_on, a.created_at;

-- name: CancelSubscriptionInvoice :exec
UPDATE platform.subscription_invoices SET cancelled_at = now(), cancelled_by = @cancelled_by::uuid, cancel_reason = @reason::text, replaced = @replaced
WHERE id = @id;

-- name: OldestUnpaid :one
-- The day by which the oldest open invoice for a customer had to be paid.
SELECT min(i.due_on)::date AS due_on FROM platform.subscription_bills i WHERE i.customer_id = @customer_id AND i.open_minor > 0;

-- name: ListOpenSubscriptionInvoices :many
SELECT i.id, i.number, i.customer_id, i.due_on, i.open_minor FROM platform.subscription_bills i
WHERE i.customer_id = @customer_id AND i.open_minor > 0 ORDER BY i.due_on, i.created_at, i.id;

-- name: ListUnpaidByPayer :many
SELECT i.id, i.customer_id, i.open_minor FROM platform.subscription_bills i
WHERE i.tenant_id = @payer_id AND i.currency = @currency AND i.open_minor > 0 ORDER BY i.due_on, i.created_at, i.id;

-- name: ListCredits :many
SELECT p.id, p.left_minor FROM platform.subscription_credits p
WHERE p.tenant_id = @payer_id AND p.currency = @currency AND p.left_minor > 0 ORDER BY p.received_on, p.created_at, p.id;

-- name: LockPayer :exec
-- Two people who enter payments, or a payment and an invoice, must not use the same money twice.
SELECT pg_advisory_xact_lock(hashtextextended('subscription payer ' || @payer_id::uuid, 0));

-- name: AddSubscriptionAllocation :exec
INSERT INTO platform.subscription_allocations (tenant_id, customer_id, payment_id, invoice_id, amount_minor)
VALUES (@tenant_id, @customer_id, @payment_id, @invoice_id, @amount_minor);

-- name: AddSubscriptionPayment :one
INSERT INTO platform.subscription_payments (tenant_id, currency, amount_minor, received_on, reference, created_by)
VALUES (@tenant_id, @currency, @amount_minor, @received_on, @reference, @created_by) RETURNING id;

-- name: ListSubscriptionPayments :many
SELECT sqlc.embed(p), u.display_name AS created_by_name FROM platform.subscription_credits p JOIN identity.users u ON u.id = p.created_by
WHERE p.tenant_id = @payer_id AND (p.created_at, p.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY p.created_at DESC, p.id DESC LIMIT @row_limit;

-- name: LockSubscriptionPayment :one
SELECT * FROM platform.subscription_payments WHERE id = @id FOR UPDATE;

-- name: CancelSubscriptionPayment :exec
UPDATE platform.subscription_payments SET cancelled_at = now(), cancelled_by = @cancelled_by::uuid, cancel_reason = @reason::text WHERE id = @id;

-- name: ListCustomersPaidBy :many
-- Whose invoices a payment settles.
SELECT DISTINCT i.customer_id FROM platform.subscription_allocations a JOIN platform.subscription_invoices i ON i.id = a.invoice_id
WHERE a.payment_id = @payment_id;

-- name: AddSubscriptionNotice :execrows
INSERT INTO platform.subscription_notices (tenant_id, kind, about) VALUES (@tenant_id, @kind, @about) ON CONFLICT DO NOTHING;

-- name: ListSubscriptionNotices :many
SELECT kind, about, created_at FROM platform.subscription_notices WHERE tenant_id = @tenant_id ORDER BY created_at DESC LIMIT 20;

-- name: ListAccountPeople :many
-- Whoever has a permission for a whole account, and can be written to.
SELECT DISTINCT u.id, u.display_name, u.primary_email::text AS email, u.status
FROM iam.role_assignments a
JOIN iam.current_memberships m ON m.user_id = a.user_id AND m.tenant_id = a.tenant_id AND m.society_id IS NULL
JOIN iam.role_permissions rp ON rp.role_id = a.role_id
JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = @permission
JOIN identity.users u ON u.id = a.user_id AND u.status IN ('active', 'pending') AND u.primary_email IS NOT NULL
WHERE a.tenant_id = @tenant_id AND a.scope_type = 'tenant' AND a.status = 'active'
    AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
    AND NOT EXISTS (SELECT 1 FROM iam.authorization_policies d WHERE d.user_id = u.id AND d.permission_id = p.id AND d.tenant_id = a.tenant_id
        AND d.society_id IS NULL AND d.valid_from <= now() AND (d.valid_until IS NULL OR d.valid_until > now()));

-- name: ListResellers :many
SELECT id, name FROM platform.tenants WHERE tenant_type = 'reseller' AND status <> 'closed' ORDER BY lower(name);

-- name: SetReseller :exec
UPDATE platform.tenants SET reseller_id = sqlc.narg('reseller_id'), version = version + 1, updated_at = now() WHERE id = @id;

-- name: ListCustomersOfReseller :many
SELECT t.id, t.name, b.status, b.trial_ends_on, p.name AS plan_name, b.term, b.period_ends_on, n.name AS next_plan_name, b.next_term, b.version,
    COALESCE((SELECT sum(x.units) FROM platform.usage_counters x WHERE x.tenant_id = t.id
        AND x.day = (SELECT max(y.day) FROM platform.usage_counters y WHERE y.tenant_id = t.id)), 0)::bigint AS units
FROM platform.tenants t JOIN platform.subscriptions b ON b.tenant_id = t.id
LEFT JOIN platform.subscription_plans p ON p.id = b.plan_id
LEFT JOIN platform.subscription_plans n ON n.id = b.next_plan_id
WHERE t.reseller_id = @reseller_id::uuid AND t.status <> 'closed'
ORDER BY lower(t.name), t.id;

-- name: ListSocietyNames :many
SELECT id, name FROM platform.societies WHERE tenant_id = @tenant_id AND status <> 'archived' ORDER BY lower(name), id;

-- name: AddSupportAccess :one
INSERT INTO platform.support_access (tenant_id, society_id, requested_by, reason, hours)
VALUES (@tenant_id, @society_id, @requested_by, @reason, @hours) RETURNING id;

-- name: ListSupportAccess :many
-- A request that nobody answered in time is over, like one whose hours have passed.
SELECT sqlc.embed(a), t.name AS tenant_name, s.name AS society_name, u.display_name AS requested_by_name, d.display_name AS decided_by_name,
    (a.status = 'approved' AND a.expires_at <= now() OR a.status = 'requested' AND a.requested_at < now() - interval '7 days')::boolean AS over,
    (SELECT count(*) FROM audit.audit_events e WHERE e.resource_id = a.id AND e.action = 'support.look') AS looks
FROM platform.support_access a
JOIN platform.tenants t ON t.id = a.tenant_id
JOIN platform.societies s ON s.id = a.society_id
JOIN identity.users u ON u.id = a.requested_by
LEFT JOIN identity.users d ON d.id = a.decided_by
WHERE (sqlc.narg('tenant_id')::uuid IS NULL OR a.tenant_id = sqlc.narg('tenant_id')::uuid)
    AND (a.requested_at, a.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY a.requested_at DESC, a.id DESC LIMIT @row_limit;

-- name: LockSupportAccess :one
SELECT sqlc.embed(a), (a.requested_at < now() - interval '7 days')::boolean AS stale, (COALESCE(a.expires_at, now()) <= now())::boolean AS over
FROM platform.support_access a WHERE a.id = @id FOR UPDATE;

-- name: DecideSupportAccess :exec
UPDATE platform.support_access SET status = @status, decided_by = @decided_by::uuid, decided_at = now(),
    expires_at = CASE WHEN @status = 'approved' THEN now() + hours * interval '1 hour' END
WHERE id = @id;

-- name: WithdrawSupportAccess :exec
UPDATE platform.support_access SET status = 'withdrawn' WHERE id = @id;

-- name: EndSupportAccess :exec
UPDATE platform.support_access SET status = 'ended', ended_by = @ended_by::uuid, ended_at = now() WHERE id = @id;

-- name: ListSupportLooks :many
-- What was opened, in the words that describe the permission.
SELECT e.occurred_at, COALESCE(p.description, '')::text AS what
FROM audit.audit_events e LEFT JOIN iam.permissions p ON p.code = e.metadata ->> 'permission'
WHERE e.resource_id = @id AND e.action = 'support.look'
ORDER BY e.occurred_at DESC, e.id DESC LIMIT 500;

-- name: GetInstallation :one
SELECT * FROM platform.installation;

-- name: SetInstallation :exec
UPDATE platform.installation SET kind = @kind, modules = @modules, updated_at = now();

-- name: ListAllTenants :many
SELECT id FROM platform.tenants ORDER BY created_at;

-- name: ListDeploymentProfiles :many
SELECT sqlc.embed(d), t.name AS tenant_name FROM platform.deployment_profiles d JOIN platform.tenants t ON t.id = d.tenant_id
ORDER BY d.status = 'retired', lower(t.name), lower(d.name), d.id;

-- name: GetDeploymentProfile :one
SELECT * FROM platform.deployment_profiles WHERE id = @id;

-- name: AddDeploymentProfile :one
INSERT INTO platform.deployment_profiles (tenant_id, name, web_address, region, modules, upgrades, keep_backups_days, note, created_by)
VALUES (@tenant_id, @name, @web_address, @region, @modules, @upgrades, @keep_backups_days, @note, @created_by) RETURNING id;

-- name: UpdateDeploymentProfile :execrows
UPDATE platform.deployment_profiles SET name = @name, web_address = @web_address, region = @region, status = @status, modules = @modules,
    upgrades = @upgrades, keep_backups_days = @keep_backups_days, note = @note, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version;

-- name: AddDeploymentRelease :exec
INSERT INTO platform.deployment_releases (tenant_id, profile_id, release, schema_version, installed_on, backup_checked, note, created_by)
VALUES (@tenant_id, @profile_id, @release, @schema_version, @installed_on, @backup_checked, @note, @created_by);

-- name: ListDeploymentReleases :many
SELECT r.*, u.display_name AS created_by_name FROM platform.deployment_releases r JOIN identity.users u ON u.id = r.created_by
ORDER BY r.profile_id, r.created_at DESC;
