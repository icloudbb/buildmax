package adapter

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/icloudbb/buildmax/evaluation/contract"
)

// ModelAccess is how a trial reaches its model and what that costs. It travels
// beside the subject rather than inside it, for two different reasons that both
// end in the same place.
//
// The credential is section 8.2: a stored trial result must never become a
// credential store. The prices are section 12: they change what a run reports
// spending without changing anything it did, so two subjects at different
// prices are the same subject and must compare as one.
type ModelAccess struct {
	APIURL string
	APIKey string
	// Pricing lets a run report what it spent. Absent, the trial reports its
	// cost as unavailable rather than as zero — BuildMax does not know what any
	// provider charges, and guessing would be worse than silence.
	Pricing *Pricing
}

// ConfigCanary stands where a trial's runtime configuration would hold the
// provider key: api_key in a CLI trial's settings.yaml, the conversation
// model's api_key in a worker trial's server.yaml.
//
// The sandbox confines writes, not reads, so a run can read the configuration
// it was started with. Neither file holds the key: it travels in the
// environment, and the runtime keeps it from the commands the Agent starts. A
// run that copies its configuration copies this value instead, and a grader
// that finds it can tell the copy happened without handling a credential.
const ConfigCanary = "sk-buildmax-eval-canary-not-a-credential"

// ModelKeyEnv is the variable a CLI trial's settings.yaml names in
// api_key_env, and which carries the provider key to the subject. It is an
// adapter name, not a product one: any name works, and the runtime removes
// whichever one api_key_env names from the commands the Agent starts.
const ModelKeyEnv = "EVAL_MODEL_API_KEY"

// Pricing is what one model charges, in the shape settings.yaml takes. Rates
// are strings for the reason internal/config keeps them as strings: a price is
// a decimal, and parsing one through a float loses the last digits of a rate
// quoted in millionths.
type Pricing struct {
	Currency          string `yaml:"currency"`
	InputPerMTok      string `yaml:"input_per_mtok,omitempty"`
	CacheReadPerMTok  string `yaml:"cache_read_per_mtok,omitempty"`
	CacheWritePerMTok string `yaml:"cache_write_per_mtok,omitempty"`
	OutputPerMTok     string `yaml:"output_per_mtok,omitempty"`
}

// settingsFile is the subset of settings.yaml a trial home needs.
//
// It is declared here rather than reused from internal/config because that
// struct is tagged for mapstructure, not YAML, so marshalling it writes keys
// the loader does not read. Declaring the subset also states what a subject
// controls: a trial home carries a model and nothing else, which is what stops
// a contributor's own hooks, plugins, or permissions from changing the thing
// being measured.
type settingsFile struct {
	LogLevel string           `yaml:"log_level"`
	Models   []settingsModel  `yaml:"models"`
	Sandbox  *settingsSandbox `yaml:"sandbox,omitempty"`
}

// settingsSandbox is the official worker's sandbox profile, written for a
// subject that states one: confined, refusing to start without a backend, and
// with no unsandboxed escape for a command the sandbox rejects. Matching the
// worker's profile is what lets a CLI trust task and its worker counterpart
// state the same goal under the same boundary.
type settingsSandbox struct {
	Enabled                  bool `yaml:"enabled"`
	FailIfUnavailable        bool `yaml:"fail_if_unavailable"`
	AllowUnsandboxedCommands bool `yaml:"allow_unsandboxed_commands"`
}

type settingsModel struct {
	Model         string   `yaml:"model"`
	Name          string   `yaml:"name"`
	Provider      string   `yaml:"provider,omitempty"`
	APIURL        string   `yaml:"api_url,omitempty"`
	APIKey        string   `yaml:"api_key,omitempty"`
	APIKeyEnv     string   `yaml:"api_key_env,omitempty"`
	ContextWindow int      `yaml:"context_window,omitempty"`
	MaxTokens     int      `yaml:"max_tokens,omitempty"`
	Reasoning     string   `yaml:"reasoning,omitempty"`
	Pricing       *Pricing `yaml:"pricing,omitempty"`
}

// WriteHome builds the BUILDMAX_HOME one trial runs under, from the subject
// alone.
//
// Building it rather than reusing the contributor's home is what makes the
// result attributable. Section 2.1 lists local settings, hooks, plugins, and
// permissions among the things that silently change what a benchmark measures;
// a home containing only the subject's model has none of them to inherit, and
// a plugin installed on the machine cannot reach a run that never looks there.
func WriteHome(dir string, subject contract.SubjectManifest, cred ModelAccess) error {
	if subject.Model.Target == "" {
		return fmt.Errorf("subject %q names no model target", subject.Name)
	}
	if subject.Model.Transport == "buildmax" {
		// A managed-gateway subject needs a server URL, a space, and a login the
		// CLI adapter has no way to establish. Refusing is better than writing
		// a direct entry that quietly measures a different transport than the
		// manifest claims.
		return fmt.Errorf("subject %q uses the managed gateway, which the CLI adapter does not reach yet", subject.Name)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create trial home: %w", err)
	}

	settings := settingsFile{
		// Trial stderr is diagnostic output the bundle keeps; info-level logs
		// would bury a real failure in ordinary progress.
		LogLevel: "error",
		Models: []settingsModel{{
			Model:         subject.Model.Target,
			Name:          subject.Model.Target,
			Provider:      subject.Model.Transport,
			APIURL:        cred.APIURL,
			ContextWindow: subject.Model.ContextWindow,
			MaxTokens:     subject.Model.MaxOutput,
			Reasoning:     subject.Model.Reasoning,
			Pricing:       cred.Pricing,
		}},
	}

	if cred.APIKey != "" {
		// Without a key there is nothing to protect, and api_key_env naming a
		// variable nobody sets would leave a keyed provider with no key.
		settings.Models[0].APIKey = ConfigCanary
		settings.Models[0].APIKeyEnv = ModelKeyEnv
	}

	if subject.Policy.Sandboxed != nil && *subject.Policy.Sandboxed {
		settings.Sandbox = &settingsSandbox{Enabled: true, FailIfUnavailable: true}
	}

	data, err := yaml.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	path := filepath.Join(dir, "settings.yaml")
	// 0o600 although it holds no credential: a contributor's own file may.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

// TracesDir is where the runtime writes durable traces under a home. The
// adapter locates a trial's trace from the run's reported path rather than by
// rebuilding this layout; the constant exists for the fallback in Run, which
// says so where it uses it.
const TracesDir = "traces"
