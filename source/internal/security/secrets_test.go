package security

import (
	"strings"
	"testing"
)

func TestSecretClassification(t *testing.T) {
	for _, key := range []string{"rcon.password", "management-server-secret", "password",
		"forwarding-secret", "plugin.api-token", "DiscoveryToken"} {
		if !IsSecretKey(key) {
			t.Errorf("%s should be secret", key)
		}
	}
	for _, key := range []string{"enable-rcon", "secret_configured", "white-list", "motd", "online-mode"} {
		if IsSecretKey(key) {
			t.Errorf("%s should not be secret", key)
		}
	}
	for _, path := range []string{"server.properties", "serverconfig.txt", "keys/identity.key",
		"config/default/secrets.json", "mods/Hytale_DiscoveryModule/DiscoveryModule.json",
		"server.properties.bonghos-backup-2026", "cert.pem"} {
		if !IsSecretPath(path) {
			t.Errorf("%s should be secret-bearing", path)
		}
	}
	for _, path := range []string{"world/level.dat", "whitelist.json", "ops.json", "mods/example.jar"} {
		if IsSecretPath(path) {
			t.Errorf("%s should not be secret-bearing", path)
		}
	}
	if !SecretBearingPaths([]string{"world", "server.properties"}) ||
		!SecretBearingPaths([]string{"keys", "config"}) ||
		SecretBearingPaths([]string{"world", "world_nether"}) {
		t.Error("secret-bearing scope classification wrong")
	}
}

func TestMaskAndRedact(t *testing.T) {
	masked, keys := MaskProperties(map[string]string{
		"motd": "hi", "rcon.password": "hunter2", "management-server-secret": "",
	})
	if masked["motd"] != "hi" || masked["rcon.password"] != MaskedSecret ||
		masked["management-server-secret"] != "" || len(keys) != 2 {
		t.Errorf("masking wrong: %v %v", masked, keys)
	}
	for _, line := range []string{
		"rcon.password=hunter2 enabled",
		`"DiscoveryToken": "abc123"`,
		"Password: hunter2",
		"Authorization: Bearer abc.def",
	} {
		out := RedactText(line)
		if strings.Contains(out, "hunter2") || strings.Contains(out, "abc123") || strings.Contains(out, "abc.def") {
			t.Errorf("redaction leaked in %q -> %q", line, out)
		}
	}
	if out := RedactText("white-list=true secret_configured=true"); out != "white-list=true secret_configured=true" {
		t.Errorf("redaction touched non-secrets: %q", out)
	}
}

// Loona pre-stable review: classification gaps and directory bypass.
func TestSecretClassificationGaps(t *testing.T) {
	for _, key := range []string{"api-key", "apikey", "api_key", "apiKey",
		"private-key", "privateKey", "credential", "credentials",
		"auth", "auth-token", "webhook", "webhook-url", "webhookUrl",
		"access-key", "secret-key", "client-secret", "passwd",
		"discord.webhook-url", "plugin.api-key"} {
		if !IsSecretKey(key) {
			t.Errorf("%s should be secret", key)
		}
	}
	for _, key := range []string{"author", "public-key", "webhook-enabled",
		"secret_configured", "auth-enabled", "password-required",
		"api-url", "token-expiry"} {
		if IsSecretKey(key) {
			t.Errorf("%s should not be secret", key)
		}
	}
	// The directory itself is secret, not only its children: a non-owner
	// must not rename/copy/delete/list the whole tree.
	for _, path := range []string{"keys", "config", "plugins",
		"config/paper-global.yml", "plugins/Essentials/config.yml",
		"Server/config/settings.yml", "velocity.toml", "paper-global.yml",
		".env", "nested/.env.local", "cert.key"} {
		if !IsSecretPath(path) {
			t.Errorf("%s should be secret-bearing", path)
		}
	}
	for _, path := range []string{"world/level.dat", "mods/example.jar",
		"world/configs/readme.txt", "plugin-data/readme.txt"} {
		if IsSecretPath(path) {
			t.Errorf("%s should not be secret-bearing", path)
		}
	}
	if !SecretBearingPaths([]string{"plugins"}) ||
		!SecretBearingPaths([]string{"defaultconfigs"}) ||
		!SecretBearingPaths([]string{"mods"}) ||
		SecretBearingPaths([]string{"world", "whitelist.json"}) {
		t.Error("secret-bearing scope classification wrong for plugins/defaultconfigs/mods")
	}
}

func TestRedactTextFixtures(t *testing.T) {
	leaks := []string{"hunter2", "tailword", "abc123", "hooktoken",
		"basiccred", "sessionvalue", "pemline", "keyvalue9"}
	lines := []string{
		"password: hunter2 tailword",
		"rcon.password=hunter2 tailword more",
		"api-key: keyvalue9 tailword",
		`"webhook-url": "https://discord.example/api/webhooks/1/hooktoken"`,
		"posting to https://discord.example/api/webhooks/1/hooktoken now",
		"clone https://user:basiccred@example.invalid/repo.git",
		"Authorization: Basic basiccred",
		"Cookie: session=sessionvalue; other=1",
		"-----BEGIN " + "PRIVATE KEY-----\npemline\n-----END " + "PRIVATE KEY-----",
		"private-key=abc123 tailword",
		"credential: abc123 tailword",
	}
	for _, line := range lines {
		out := RedactText(line)
		for _, leak := range leaks {
			if strings.Contains(out, leak) {
				t.Errorf("redaction leaked %q in %q -> %q", leak, line, out)
			}
		}
	}
	if out := RedactText("author=someone public-key=abc123"); !strings.Contains(out, "someone") {
		t.Errorf("redaction touched non-secrets: %q", out)
	}
}
