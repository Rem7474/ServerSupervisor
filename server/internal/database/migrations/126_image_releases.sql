-- What the registries state about one image, keyed by repository and digest.
-- An image never changes for a digest, so a resolved row is kept until the
-- version rules change (rules_version); a failed reading is retried after
-- retry_after. Digests are stored without their "sha256:" prefix.
CREATE TABLE image_releases (
    repository text NOT NULL,
    digest text NOT NULL,
    version text NOT NULL DEFAULT '',
    source text NOT NULL DEFAULT '',
    registry_tag text NOT NULL DEFAULT '',
    built_at timestamp with time zone,
    platform_digests text[] NOT NULL DEFAULT '{}',
    reason text NOT NULL DEFAULT '',
    rules_version integer NOT NULL DEFAULT 0,
    resolved_at timestamp with time zone DEFAULT now() NOT NULL,
    retry_after timestamp with time zone,
    PRIMARY KEY (repository, digest)
);

CREATE INDEX idx_image_releases_digest ON image_releases (digest);

ALTER TABLE docker_image_versions ADD COLUMN unknown_reason text NOT NULL DEFAULT '';

-- Every digest under which the container's repository published its image.
ALTER TABLE docker_containers ADD COLUMN image_digests text[] NOT NULL DEFAULT '{}';
