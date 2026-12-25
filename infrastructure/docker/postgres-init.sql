-- Logins for local development. In production, create the same roles with managed passwords:
-- see docs/operations/deployment.md.
CREATE ROLE communityos_app NOLOGIN;
CREATE ROLE communityos_api LOGIN PASSWORD 'local-api' IN ROLE communityos_app;
CREATE ROLE communityos_owner LOGIN PASSWORD 'local-owner';
ALTER DATABASE communityos OWNER TO communityos_owner;
