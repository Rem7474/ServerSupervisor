-- Network policy: zones, their members, and the flows allowed between them.
-- The policy states intent; it is compared against what is observed and what
-- the Proxmox firewall enforces, and never written to Proxmox by itself.

CREATE TABLE IF NOT EXISTS network_zones (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key         text NOT NULL UNIQUE CHECK (key ~ '^[a-z][a-z0-9_-]{0,31}$'),
    label       text NOT NULL,
    description text NOT NULL DEFAULT '',
    color       text NOT NULL DEFAULT '#6c757d',
    -- A proxy host declared in NPM may open a flow towards a member of this
    -- zone without approval (see the NPM-derived flows).
    npm_allowed boolean NOT NULL DEFAULT false,
    sort        integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO network_zones (key, label, description, color, npm_allowed, sort) VALUES
    ('admin',    'Administration', 'Hyperviseur, supervision, sauvegarde', '#d63939', false, 10),
    ('dmz',      'DMZ',            'Reverse proxy et services exposés',      '#f76707', false, 20),
    ('apps',     'Applications',   'Services applicatifs derrière le reverse proxy', '#2fb344', true, 30),
    ('iot',      'IoT',            'Objets connectés et brokers',            '#4299e1', false, 40),
    ('sandbox',  'Sandbox',        'Environnements de test et d''automatisation', '#ae3ec9', false, 50),
    ('external', 'Externe',        'Internet et tout ce qui est hors du réseau local', '#868e96', false, 60)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS network_zone_members (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    zone_id    uuid NOT NULL REFERENCES network_zones(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('host', 'proxmox_guest', 'cidr', 'ip')),
    ref        text NOT NULL CHECK (ref <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (zone_id, kind, ref)
);

CREATE INDEX IF NOT EXISTS idx_network_zone_members_ref ON network_zone_members (kind, ref);

-- status 'pending' marks a flow proposed by an automatic source that needs an
-- admin's approval before it counts as declared policy.
CREATE TABLE IF NOT EXISTS network_flow_rules (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    src_kind   text NOT NULL CHECK (src_kind IN ('zone', 'host', 'proxmox_guest', 'cidr', 'ip')),
    src_ref    text NOT NULL CHECK (src_ref <> ''),
    dst_kind   text NOT NULL CHECK (dst_kind IN ('zone', 'host', 'proxmox_guest', 'cidr', 'ip')),
    dst_ref    text NOT NULL CHECK (dst_ref <> ''),
    proto      text NOT NULL CHECK (proto IN ('tcp', 'udp', 'icmp', 'any')),
    ports      text NOT NULL DEFAULT '',
    reason     text NOT NULL CHECK (btrim(reason) <> ''),
    owner      text NOT NULL DEFAULT '',
    enabled    boolean NOT NULL DEFAULT true,
    status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'pending')),
    origin     text NOT NULL DEFAULT 'manual' CHECK (origin IN ('manual', 'learned', 'imported', 'npm')),
    expires_at timestamptz,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_network_flow_rules_src ON network_flow_rules (src_kind, src_ref);
CREATE INDEX IF NOT EXISTS idx_network_flow_rules_dst ON network_flow_rules (dst_kind, dst_ref);
