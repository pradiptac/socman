-- Without the memory of former people, what somebody with a deleted account did would vanish from the lists.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM identity.users WHERE status = 'deleted') OR EXISTS (SELECT 1 FROM community.blocks) OR EXISTS (SELECT 1 FROM community.reports) THEN
        RAISE EXCEPTION 'there are deleted accounts, blocked people or reports that the version before cannot keep';
    END IF;
END
$$;

DROP TABLE community.reports, community.rule_acceptances, community.blocks;
ALTER TABLE organization.notices DROP COLUMN by_lead;
ALTER TABLE community.settings DROP COLUMN own_words;
ALTER TABLE identity.users DROP COLUMN deleted_at;
REVOKE DELETE ON identity.credentials, communications.message_preferences FROM communityos_app;
DROP POLICY tenant_former ON identity.users;
DROP TRIGGER remember_person ON procurement.vendor_contacts;
DROP TRIGGER remember_person ON hr.employees;
DROP TRIGGER remember_person ON resident.residents;
DROP FUNCTION iam.remember_person;
DROP TABLE iam.former_people;
