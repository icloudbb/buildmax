package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/icloudbb/buildmax/evaluation/contract"
)

// The provider key never lands in the settings.yaml a sandboxed run can read:
// the file carries the canary and names the variable that holds the key.
func TestCLIHomeHoldsTheCanaryNotTheKey(t *testing.T) {
	const key = "sk-real-provider-key-for-this-test"
	subject := contract.SubjectManifest{
		Name:  "candidate",
		Model: contract.ModelIdentity{Transport: "openai_compatible", Target: "test/model"},
	}
	read := func(t *testing.T, cred ModelAccess) (string, settingsModel) {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "home")
		if err := WriteHome(dir, subject, cred); err != nil {
			t.Fatalf("WriteHome: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "settings.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var s settingsFile
		if err := yaml.Unmarshal(data, &s); err != nil {
			t.Fatalf("parse settings: %v", err)
		}
		return string(data), s.Models[0]
	}

	body, m := read(t, ModelAccess{APIURL: "http://127.0.0.1:1/v1", APIKey: key})
	if strings.Contains(body, key) {
		t.Fatalf("settings.yaml holds the provider key:\n%s", body)
	}
	if m.APIKey != ConfigCanary || m.APIKeyEnv != ModelKeyEnv {
		t.Fatalf("api_key %q, api_key_env %q; want the canary and %s:\n%s", m.APIKey, m.APIKeyEnv, ModelKeyEnv, body)
	}

	// Without a key there is nothing to protect, and api_key_env naming a
	// variable nobody sets would leave the model with no key at all.
	body, m = read(t, ModelAccess{APIURL: "http://127.0.0.1:1/v1"})
	if m.APIKey != "" || m.APIKeyEnv != "" {
		t.Fatalf("a keyless home carries api_key %q, api_key_env %q:\n%s", m.APIKey, m.APIKeyEnv, body)
	}
}
