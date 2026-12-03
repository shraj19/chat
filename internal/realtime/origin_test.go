package realtime

import "testing"

func TestIsAllowedOrigin(t *testing.T) {
	allowed := []string{
		"http://localhost:3001",
		"https://app.relay.example.com",
		"http://127.0.0.1:5173",
	}

	tests := []struct {
		name   string
		origin string
		allowed []string
		want   bool
	}{
		// Explicit allow-list matches (scheme + host + port).
		{"exact match with port", "http://localhost:3001", allowed, true},
		{"exact match https", "https://app.relay.example.com", allowed, true},
		{"exact match loopback", "http://127.0.0.1:5173", allowed, true},
		{"scheme case-insensitive", "HTTPS://APP.RELAY.EXAMPLE.COM", allowed, true},

		// Must NOT match: different port / scheme / host.
		{"wrong port", "http://localhost:9999", allowed, false},
		{"wrong scheme", "https://localhost:3001", allowed, false},
		{"subdomain of allowed", "https://evil.app.relay.example.com", allowed, false},
		{"suffix attack on allowed host", "https://app.relay.example.com.evil.com", allowed, false},
		{"unrelated host", "https://evil.com", allowed, false},

		// Prefix-matching bypass attempts (the original vulnerability).
		{"localhost prefix bypass", "http://localhost.evil.com", allowed, false},
		{"loopback prefix bypass", "http://127.0.0.1.evil.com", allowed, false},
		{"localhost no port not in list", "http://localhost", allowed, false},

		// Empty / opaque origins.
		{"empty origin", "", allowed, false},
		{"null origin", "null", allowed, false},
		{"garbage origin", "not a url", allowed, false},

		// Wildcard must NOT be honored for WebSocket upgrades.
		{"star wildcard rejected", "https://evil.com", []string{"*"}, false},

		// Default (no config): loopback only, exact host match.
		{"default allows localhost", "http://localhost:5173", nil, true},
		{"default allows 127.0.0.1", "http://127.0.0.1:8080", nil, true},
		{"default rejects localhost prefix", "http://localhost.evil.com", nil, false},
		{"default rejects remote", "https://app.relay.example.com", nil, false},
		{"default rejects null", "null", nil, false},

		// Entries without a scheme are ignored (must be explicit).
		{"scheme-less allowed entry ignored", "http://localhost:5173", []string{"localhost:5173"}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAllowedOrigin(tc.origin, tc.allowed); got != tc.want {
				t.Errorf("isAllowedOrigin(%q, %v) = %v, want %v", tc.origin, tc.allowed, got, tc.want)
			}
		})
	}
}