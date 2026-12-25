-- The communityos_app role is left in place: other databases in the cluster may use it.
DROP SCHEMA audit;
DROP SCHEMA integrations;
DROP SCHEMA iam;
DROP SCHEMA identity;
DROP FUNCTION platform.reject_change();
DROP FUNCTION platform.is_system_scope();
DROP FUNCTION platform.current_tenant_id();
DROP SCHEMA platform;
