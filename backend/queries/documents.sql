-- name: SetFileScan :execrows
UPDATE documents.files SET scan = @scan, scanned_at = now() WHERE id = @id AND scan = 'waiting';

-- name: OwnsAUnit :one
SELECT EXISTS (SELECT 1 FROM property.unit_owners o WHERE o.society_id = @society_id AND o.user_id = @user_id::uuid)::boolean;

-- name: ListDocuments :many
-- A document whose file did not arrive is shown only to those who can add it.
SELECT sqlc.embed(d), COALESCE(v.number, 0)::integer AS version_number, f.file_name, f.size_bytes, f.scan, u.code AS unit_code
FROM documents.documents d
LEFT JOIN property.units u ON u.id = d.unit_id
LEFT JOIN documents.document_versions v ON v.document_id = d.id
    AND v.number = (SELECT max(n.number) FROM documents.document_versions n WHERE n.document_id = d.id)
LEFT JOIN documents.files f ON f.id = v.file_id
WHERE d.society_id = @society_id AND (v.id IS NOT NULL OR @manages::boolean)
    AND (d.audience = ANY(@audiences::text[]) OR d.audience = 'unit'
        AND EXISTS (SELECT 1 FROM documents.unit_readers a WHERE a.document_id = d.id AND a.user_id = @user_id::uuid))
    AND (sqlc.narg('unit_id')::uuid IS NULL OR d.unit_id = sqlc.narg('unit_id')::uuid)
    AND (d.status = 'withdrawn') = @withdrawn::boolean
    AND (@category::text = '' OR d.category = @category::text)
    AND (@search::text = '' OR strpos(lower(d.title || ' ' || COALESCE(d.description, '')), lower(@search::text)) > 0)
    AND (d.updated_at, d.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY d.updated_at DESC, d.id DESC
LIMIT @row_limit;

-- name: GetDocument :one
SELECT * FROM documents.documents WHERE id = @id;

-- name: ListDocumentUnitReaders :many
SELECT a.user_id FROM documents.unit_readers a WHERE a.document_id = @document_id;

-- name: MayReadUnitDocument :one
SELECT EXISTS (SELECT 1 FROM documents.unit_readers a WHERE a.document_id = @document_id AND a.user_id = @user_id::uuid)::boolean;

-- name: LockDocument :one
SELECT * FROM documents.documents WHERE id = @id FOR UPDATE;

-- name: CreateDocument :one
INSERT INTO documents.documents (tenant_id, society_id, title, category, description, audience, unit_id, sensitive, created_by)
VALUES (@tenant_id, @society_id, @title, @category, @description, @audience, @unit_id, @sensitive, @created_by) RETURNING id;

-- name: UpdateDocument :execrows
UPDATE documents.documents SET title = @title, category = @category, description = @description, audience = @audience,
    unit_id = @unit_id, sensitive = @sensitive, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version;

-- name: SetDocumentWithdrawn :exec
-- Without a reason it can be seen again.
UPDATE documents.documents SET status = CASE WHEN sqlc.narg('reason')::text IS NULL THEN 'current' ELSE 'withdrawn' END,
    withdrawn_reason = sqlc.narg('reason')::text, version = version + 1, updated_at = now()
WHERE id = @id;

-- name: AddDocumentVersion :one
WITH added AS (
    INSERT INTO documents.document_versions (tenant_id, society_id, document_id, number, file_id, created_by)
    SELECT d.tenant_id, d.society_id, d.id, COALESCE((SELECT max(v.number) FROM documents.document_versions v WHERE v.document_id = d.id), 0) + 1,
        @file_id, @created_by
    FROM documents.documents d WHERE d.id = @document_id
    RETURNING number, document_id
), touched AS (
    UPDATE documents.documents d SET updated_at = now(), version = version + 1 FROM added WHERE d.id = added.document_id
)
SELECT number FROM added;

-- name: ListDocumentVersions :many
-- The newest first.
SELECT v.number, v.created_at, u.display_name AS created_by_name, sqlc.embed(f)
FROM documents.document_versions v
JOIN documents.files f ON f.id = v.file_id
LEFT JOIN identity.users u ON u.id = v.created_by
WHERE v.document_id = @document_id
ORDER BY v.number DESC;

-- name: ListDocumentReaders :many
SELECT e.occurred_at, u.display_name AS name, (e.metadata ->> 'version')::integer AS number
FROM audit.audit_events e JOIN identity.users u ON u.id = e.actor_user_id
WHERE e.action = 'documents.document.open' AND e.resource_id = @document_id::uuid
ORDER BY e.occurred_at DESC LIMIT 100;

-- name: GetRetentionPeriods :one
SELECT * FROM documents.retention_periods WHERE society_id = @society_id;

-- name: SetRetentionPeriods :exec
INSERT INTO documents.retention_periods (tenant_id, society_id, visitor_months, incident_months, maintenance_months, account_months, updated_by)
VALUES (@tenant_id, @society_id, @visitor_months, @incident_months, @maintenance_months, @account_months, @updated_by)
ON CONFLICT (society_id) DO UPDATE SET visitor_months = EXCLUDED.visitor_months, incident_months = EXCLUDED.incident_months,
    maintenance_months = EXCLUDED.maintenance_months, account_months = EXCLUDED.account_months, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: CountOldRecords :one
-- What is past its period. This module only counts it.
SELECT
    (SELECT count(*) FROM security.visits v WHERE v.society_id = @society_id AND v.created_at < now() - make_interval(months => @visitor_months::integer)) AS visits,
    (SELECT count(*) FROM integrations.device_events e WHERE e.society_id = @society_id AND e.kind <> 'attendance'
        AND e.received_at < now() - make_interval(months => @visitor_months::integer)) AS device_events,
    (SELECT count(*) FROM security.incidents i WHERE i.society_id = @society_id AND i.created_at < now() - make_interval(months => @incident_months::integer)
        AND i.status = 'closed') AS incidents,
    (SELECT count(*) FROM maintenance.tickets t WHERE t.society_id = @society_id AND t.ended_at < now() - make_interval(months => @maintenance_months::integer)) AS tickets,
    (SELECT count(*) FROM finance.journals j WHERE j.society_id = @society_id AND j.status = 'posted'
        AND j.posted_on < CURRENT_DATE - make_interval(months => @account_months::integer)) AS journals;
