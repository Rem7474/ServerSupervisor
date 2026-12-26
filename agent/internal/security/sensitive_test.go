package security

import "testing"

func TestIsEnvKeySensitive(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"RESTIC_PASSWORD", true},
		{"RESTIC_PASSWORD_FILE", true},
		{"OS_PASSWORD", true},
		{"SMTP_PASSWORD", true},
		{"SWIFT_API_KEY", true},
		{"ST_AUTH", true},
		{"AWS_SECRET_ACCESS_KEY", true},
		{"RESTIC_REPOSITORY", false},
		{"SS_BACKUP_SITE_NAME", false},
		{"PATH", false},
	}
	for _, tt := range tests {
		if got := IsEnvKeySensitive(tt.key); got != tt.want {
			t.Errorf("IsEnvKeySensitive(%q) = %v, want %v", tt.key, got, tt.want)
		}
	}
}

func TestFilterYAML(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "colon style redacted",
			input: "password: supersecret",
			want:  "password: [REDACTED]",
		},
		{
			name:  "equals style redacted (previously a gap)",
			input: "RESTIC_PASSWORD=supersecret",
			want:  "RESTIC_PASSWORD= [REDACTED]",
		},
		{
			name:  "non-sensitive line passes through",
			input: "snapshot_id: abc123",
			want:  "snapshot_id: abc123",
		},
		{
			name:  "swift credential redacted",
			input: "SWIFT_API_KEY=xyz",
			want:  "SWIFT_API_KEY= [REDACTED]",
		},
	}
	tests = append(tests, []struct{ name, input, want string }{
		{"sensitive word inside the key", "  SECRET_KEY_BASE: abc", "  SECRET_KEY_BASE: [REDACTED]"},
		{"quoted list variable", `  - "MYSQL_PASSWORD_ROOT=abc"`, `  - "MYSQL_PASSWORD_ROOT= [REDACTED]`},
		{"credentials in a URL keep the host", "  DATABASE_URL: postgres://app:s3cr@t@db:5432/x", "  DATABASE_URL: postgres://app:***@db:5432/x"},
		{"URL without a user", "  REDIS_URL: redis://:s3cret@cache:6379/0", "  REDIS_URL: redis://:***@cache:6379/0"},
		{"flag argument in a list", "  - --requirepass\n  - s3cret\n  - --port\n  - \"6379\"", "  - --requirepass\n  - [REDACTED]\n  - --port\n  - \"6379\""},
		{"flag argument on one line", "  - redis-server --requirepass s3cret --port 6379", "  - redis-server --requirepass *** --port 6379"},
		{"multi-line value", "  TLS_PRIVATE_KEY: |-\n    line1\n    line2\n  image: x", "  TLS_PRIVATE_KEY: [REDACTED]\n  image: x"},
		{"service named after a sensitive word stays", "  authentik-server:\n    image: ghcr.io/goauthentik/server:2026.1", "  authentik-server:\n    image: ghcr.io/goauthentik/server:2026.1"},
		{"volume path stays", "      - /opt/authentik/media:/media", "      - /opt/authentik/media:/media"},
	}...)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FilterYAML(tt.input); got != tt.want {
				t.Errorf("FilterYAML(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
