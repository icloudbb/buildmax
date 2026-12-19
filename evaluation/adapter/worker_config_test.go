package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/evaluation/contract"
	"github.com/icloudbb/buildmax/internal/config"
)

// The provider key never lands in the server.yaml a sandboxed run can read:
// the file carries the canary, and the key travels in the environment that
// overrides it.
func TestWorkerConfigHoldsTheCanaryNotTheKey(t *testing.T) {
	const key = "sk-real-provider-key-for-this-test"
	w := &Worker{Credential: ModelAccess{APIURL: "http://127.0.0.1:1/v1", APIKey: key}}
	layout := w.layout(t.TempDir(), Trial{Task: contract.Task{ID: "t"}})
	subject := contract.SubjectManifest{Name: "s", Model: contract.ModelIdentity{Target: "test/model"}}
	if err := w.writeServerConfig(layout, "http://127.0.0.1:2", subject); err != nil {
		t.Fatalf("writeServerConfig: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(layout.home, "server.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) {
		t.Fatalf("server.yaml holds the provider key:\n%s", data)
	}
	if !strings.Contains(string(data), WorkerConfigCanary) {
		t.Fatalf("server.yaml holds no canary where the key would be:\n%s", data)
	}

	// Without a key there is nothing to protect, and a canary nothing overrides
	// would reach the provider as the key.
	w.Credential.APIKey = ""
	if got := w.configAPIKey(); got != "" {
		t.Fatalf("configAPIKey() = %q with no key, want empty", got)
	}
	if config.EnvKeyBuildmaxConversationAPIKey != "BUILDMAX_CONVERSATION_MODEL_API_KEY" {
		t.Fatalf("the override is %s; the canary comment and docs name BUILDMAX_CONVERSATION_MODEL_API_KEY",
			config.EnvKeyBuildmaxConversationAPIKey)
	}
}
