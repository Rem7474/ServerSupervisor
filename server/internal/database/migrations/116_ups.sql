-- UPS supervision through Network UPS Tools: the server reads upsd itself.

-- An upsd server. username/password are only needed to act on a UPS; the
-- password is stored like the other integration secrets and never returned.
CREATE TABLE IF NOT EXISTS ups_connections (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name              VARCHAR(255) NOT NULL,
    host              VARCHAR(255) NOT NULL,
    port              INTEGER NOT NULL DEFAULT 3493 CHECK (port BETWEEN 1 AND 65535),
    username          VARCHAR(255) NOT NULL DEFAULT '',
    password          TEXT NOT NULL DEFAULT '',
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    poll_interval_sec INTEGER NOT NULL DEFAULT 10 CHECK (poll_interval_sec BETWEEN 5 AND 300),
    last_error_reason VARCHAR(32) NOT NULL DEFAULT '',
    last_error        TEXT NOT NULL DEFAULT '',
    last_error_at     TIMESTAMPTZ,
    last_success_at   TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (host, port)
);

-- One UPS of an upsd server, with its last reading. status and variables keep
-- the last known values while the UPS cannot be read: comm_state tells whether
-- they are current. The *_since columns date the conditions in progress, so a
-- restart of the server neither forgets nor repeats a transition.
CREATE TABLE IF NOT EXISTS ups_devices (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    connection_id         UUID NOT NULL REFERENCES ups_connections(id) ON DELETE CASCADE,
    name                  VARCHAR(255) NOT NULL,
    description           TEXT NOT NULL DEFAULT '',
    -- '' = never read; ok; stale, driver, rejected (answers of upsd about this
    -- UPS); missing (no longer in ups.conf); unreachable (upsd itself).
    comm_state            VARCHAR(16) NOT NULL DEFAULT '',
    status                TEXT NOT NULL DEFAULT '',
    variables             JSONB NOT NULL DEFAULT '{}'::jsonb,
    on_battery_since      TIMESTAMPTZ,
    low_battery_since     TIMESTAMPTZ,
    replace_battery_since TIMESTAMPTZ,
    comm_lost_since       TIMESTAMPTZ,
    last_ok_at            TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (connection_id, name)
);

-- Machines a UPS feeds. A host with two power supplies may hang on two UPS.
CREATE TABLE IF NOT EXISTS ups_hosts (
    ups_id  UUID NOT NULL REFERENCES ups_devices(id) ON DELETE CASCADE,
    host_id VARCHAR(64) NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    PRIMARY KEY (ups_id, host_id)
);
CREATE INDEX IF NOT EXISTS idx_ups_hosts_host ON ups_hosts (host_id);

CREATE TABLE IF NOT EXISTS ups_events (
    id             BIGSERIAL PRIMARY KEY,
    ups_id         UUID NOT NULL REFERENCES ups_devices(id) ON DELETE CASCADE,
    type           VARCHAR(40) NOT NULL,
    occurred_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- How long the condition that ends had lasted.
    duration_sec   BIGINT,
    battery_charge DOUBLE PRECISION,
    runtime_sec    DOUBLE PRECISION,
    username       VARCHAR(255) NOT NULL DEFAULT '',
    detail         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_ups_events_ups_at ON ups_events (ups_id, occurred_at DESC, id DESC);

-- One row per successful reading. NULL = the UPS does not expose the value.
CREATE TABLE IF NOT EXISTS ups_samples (
    ups_id          UUID NOT NULL REFERENCES ups_devices(id) ON DELETE CASCADE,
    "timestamp"     TIMESTAMPTZ NOT NULL DEFAULT now(),
    battery_charge  DOUBLE PRECISION,
    runtime_sec     DOUBLE PRECISION,
    battery_voltage DOUBLE PRECISION,
    load_percent    DOUBLE PRECISION,
    input_voltage   DOUBLE PRECISION,
    output_voltage  DOUBLE PRECISION,
    real_power      DOUBLE PRECISION,
    temperature     DOUBLE PRECISION,
    on_battery      BOOLEAN,
    PRIMARY KEY (ups_id, "timestamp")
);

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'timescaledb') THEN
    RAISE NOTICE 'TimescaleDB not available; ups_samples stays a plain table.';
    RETURN;
  END IF;
  CREATE EXTENSION IF NOT EXISTS timescaledb CASCADE;
  IF NOT EXISTS (SELECT 1 FROM timescaledb_information.hypertables WHERE hypertable_name = 'ups_samples') THEN
    PERFORM create_hypertable('ups_samples', 'timestamp', migrate_data => true);
    ALTER TABLE ups_samples SET (timescaledb.compress, timescaledb.compress_segmentby = 'ups_id');
    PERFORM add_compression_policy('ups_samples', INTERVAL '7 days');
    PERFORM add_retention_policy('ups_samples', INTERVAL '30 days');
  END IF;
END $$;
