-- Rol dedicado para Bifrost (config_store en la misma base `gratia`).
-- Contraseña POC: debe coincidir con BIFROST_DB_PASSWORD en docker-compose / .env
CREATE USER bifrost WITH PASSWORD 'bifrost_dev_change_me';

ALTER SCHEMA gratia OWNER TO gratia;
ALTER SCHEMA bifrost OWNER TO bifrost;

GRANT CONNECT ON DATABASE gratia TO bifrost;
GRANT USAGE, CREATE ON SCHEMA bifrost TO bifrost;
ALTER ROLE bifrost IN DATABASE gratia SET search_path TO bifrost, public;

GRANT USAGE, CREATE ON SCHEMA gratia TO gratia;
