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
