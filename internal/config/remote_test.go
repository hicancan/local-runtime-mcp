package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyBearerMigrationPreservesPolicyAndCredential(t *testing.T) {
	const legacy = "fixture-named-bearer-0123456789abcdef"
	const override = "fixture-override-bearer-9876543210fed"
	path := filepath.Join(t.TempDir(), FileName)
	raw := "grants:\n  remote:\n    http:\n      tools: [scope.first]\n    tokens:\n" +
		"      - id: named\n        tools: [scope.second]\n        read_only: true\n        token: " + legacy + "\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(RemoteTokenEnvVar("named"), override)
	cfg, err := Resolve(path, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	remote := cfg.Grants.Remote
	if len(remote.Callers) != 1 || len(remote.Bindings) != 1 {
		t.Fatal("migration lost named bearer caller or binding")
	}
	if grant := remote.Callers[0]; grant.Mode != "workflows" || len(grant.Tools) != 0 || !grant.ReadOnly {
		t.Fatalf("old HTTP/token intersection broadened: %+v", grant)
	}
	if b := remote.Bindings[0]; b.CredentialDigest != RemoteTokenDigest(legacy) || b.Digest() != RemoteTokenDigest(override) {
		t.Fatal("migration changed the stored credential or the active environment override")
	}
	if !remote.Bindings[0].Disabled {
		t.Fatal("legacy credentials must not auto-start a transport")
	}
	if _, err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), legacy) || strings.Contains(string(data), override) || strings.Contains(string(data), RemoteTokenDigest(override)) || strings.Contains(string(data), "tokens:") {
		t.Fatal("canonical YAML contained a raw or environment-sourced credential")
	}
	canonical, err := Load(path)
	if err != nil || len(canonical.Grants.Remote.Bindings) != 1 || canonical.Grants.Remote.Bindings[0].Digest() != RemoteTokenDigest(legacy) {
		t.Fatal("canonical configuration did not preserve the migrated credential")
	}
}
