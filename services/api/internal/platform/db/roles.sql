-- Database roles (doc 05 §2). Idempotent; run by `menuly db roles` and by dbtest
-- as a superuser, inside one transaction, under an advisory lock (roles.go).
--
--   app_migrator  owns every object; runs migrations only
--   app_tenant    subject to row-level security; tenant-scoped requests
--   app_platform  BYPASSRLS; internal platform repositories and the worker
--   app_public    public read path; column-level SELECT only
--   app_readonly  SELECT for support and reporting; NOLOGIN (no login mapping yet)
--   app_diner     a diner's request: app_tenant switches to it inside the
--                 transaction (SET LOCAL ROLE); NOLOGIN
--
-- Login roles carry no password here. Locally and in CI roles.go sets the
-- password of DATABASE_URL; on the instance peer authentication maps the
-- operating-system users to the roles (D-95).
DO $$
DECLARE
  r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['app_migrator', 'app_tenant', 'app_platform', 'app_public'] LOOP
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
      EXECUTE format('CREATE ROLE %I LOGIN', r);
    END IF;
  END LOOP;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_readonly') THEN
    CREATE ROLE app_readonly NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_diner') THEN
    CREATE ROLE app_diner NOLOGIN;
  END IF;
END
$$;

ALTER ROLE app_migrator  LOGIN   NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
ALTER ROLE app_tenant    LOGIN   NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
ALTER ROLE app_platform  LOGIN   NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION BYPASSRLS;
ALTER ROLE app_public    LOGIN   NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
ALTER ROLE app_readonly  NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
ALTER ROLE app_diner     NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
-- app_tenant may switch to app_diner and inherits nothing from it.
GRANT app_diner TO app_tenant WITH INHERIT FALSE, SET TRUE;
