-- A letter that somebody holds could no longer be checked.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM organization.letters WHERE number IS NOT NULL) THEN
        RAISE EXCEPTION 'there are issued letters that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'society.letter.%' OR code LIKE 'society.handover.%');
DELETE FROM iam.authorization_policies WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'society.letter.%' OR code LIKE 'society.handover.%');
DELETE FROM iam.permissions WHERE code LIKE 'society.letter.%' OR code LIKE 'society.handover.%';

DROP TABLE organization.handovers, organization.meeting_attendance, organization.meeting_papers, organization.letters, organization.letter_templates;
DROP FUNCTION organization.keep_letter();
