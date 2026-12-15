-- Read-only role for the API process. Run once as the owner/superuser AFTER schema.sql.
CREATE ROLE sparrow_api LOGIN PASSWORD 'sparrow_api';   -- change the password
GRANT USAGE ON SCHEMA app TO sparrow_api;
GRANT SELECT ON ALL TABLES IN SCHEMA app TO sparrow_api;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA app TO sparrow_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA app GRANT SELECT ON TABLES TO sparrow_api;
