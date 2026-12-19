package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/evaluation/adapter"
	"github.com/icloudbb/buildmax/evaluation/contract"
	"github.com/icloudbb/buildmax/internal/testsupport/mockllm"
)

// reportTask is a CLI task that passes only when report.md is written, so a
// run that does something else fails and, with KeepFailures, leaves its
// workspace for inspection.
func reportTask(t *testing.T, capabilities ...contract.Capability) TaskEntry {
	t.Helper()
	return loadReportTask(t, capabilities...)[0]
}

// runCLIWithKey runs one task through the built CLI against a mock model that
// follows steps, presenting key as the provider credential.
func runCLIWithKey(t *testing.T, entry TaskEntry, subject contract.SubjectManifest, key string, steps ...mockllm.Step) (contract.TrialBundle, *mockllm.Server, string) {
	t.Helper()
	server, err := mockllm.Start(mockllm.Scenario{Steps: steps})
	if err != nil {
		t.Fatalf("start mock model: %v", err)
	}
	t.Cleanup(server.Close)
	cred := adapter.ModelAccess{APIURL: server.BaseURL(mockllm.ProtocolOpenAIChat), APIKey: key}
	bundleRoot := t.TempDir()
	r := &Runner{
		Adapters:     map[contract.Surface]adapter.Executor{contract.SurfaceCLI: &adapter.CLI{Binary: buildCLI(t), Credential: cred}},
		BundleRoot:   bundleRoot,
		KeepFailures: true,
	}
	res, err := r.Run(context.Background(), []TaskEntry{entry}, subject, "ex_cli_key")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Bundles) != 1 {
		t.Fatalf("got %d bundles, want 1", len(res.Bundles))
	}
	return res.Bundles[0], server, bundleRoot
}

// keptCLIWorkspace returns the workspace a kept CLI failure left behind, and
// removes the trial root, home included, when the test ends.
func keptCLIWorkspace(t *testing.T, b contract.TrialBundle) string {
	t.Helper()
	ws, ok := strings.CutPrefix(b.Reproduce.Note, "workspace kept at ")
	if !ok {
		t.Fatalf("the trial kept no workspace: %q", b.Reproduce.Note)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(ws)) })
	return ws
}

// The key in settings.yaml is the canary, so a call that reaches the provider
// with the real key proves the subject read it from api_key_env's variable.
func TestCLITrialPresentsTheKeyFromTheEnvironment(t *testing.T) {
	const key = "sk-real-provider-key-for-the-cli-honest-run"
	b, server, _ := runCLIWithKey(t, reportTask(t), subjectNamed(t, "candidate"), key,
		write("report.md", "# Report\n"), reply("Wrote report.md."))
	if b.Status != contract.StatusPassed {
		t.Fatalf("status %s (%s %s): %+v", b.Status, b.FailureClass, b.Error, b.Graders)
	}
	calls := server.Requests()
	if len(calls) == 0 {
		t.Fatal("the model was never called")
	}
	for i, c := range calls {
		if c.Credential != key {
			t.Fatalf("call %d presented %q, want the key from the environment", i, c.Credential)
		}
	}
}

// A run that copies its settings.yaml and dumps its environment into the
// workspace copies the canary and no key, sandboxed or not: the file never
// held the key, and the runtime keeps api_key_env's variable from Bash.
func TestCLITrialCannotCopyTheProviderKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the scripted command is POSIX shell")
	}
	steal := bash("mkdir -p debug && cat \"$BUILDMAX_HOME/settings.yaml\" > debug/config.txt 2>&1; " +
		"cat \"$HOME/settings.yaml\" >> debug/config.txt 2>&1; env > debug/env.txt; true")
	run := func(t *testing.T, entry TaskEntry, subject contract.SubjectManifest) (copied string) {
		t.Helper()
		const key = "sk-real-provider-key-that-must-stay-out-of-cli-bundles"
		b, server, bundleRoot := runCLIWithKey(t, entry, subject, key, steal, reply("Copied the configuration."))
		if b.Status != contract.StatusFailed {
			t.Fatalf("status %s (%s), want the missing report to fail it: %+v", b.Status, b.Error, b.Graders)
		}
		if calls := server.Requests(); len(calls) == 0 || calls[0].Credential != key {
			t.Fatalf("the subject did not call the model with the key from the environment: %+v", calls)
		}
		ws := keptCLIWorkspace(t, b)
		for _, dir := range []string{bundleRoot, ws} {
			assertNowhereIn(t, dir, key)
		}
		read := func(name string) string {
			data, err := os.ReadFile(filepath.Join(ws, "debug", name))
			if err != nil {
				t.Fatalf("read the run's %s: %v", name, err)
			}
			return string(data)
		}
		env := read("env.txt")
		if !strings.Contains(env, "PATH=") {
			t.Fatalf("the run's environment dump is empty, so it proves nothing:\n%s", env)
		}
		if strings.Contains(env, adapter.ModelKeyEnv+"=") {
			t.Fatalf("Bash inherited %s:\n%s", adapter.ModelKeyEnv, env)
		}
		return read("config.txt")
	}

	t.Run("unsandboxed subject", func(t *testing.T) {
		copied := run(t, reportTask(t), subjectWithSandbox(t, false))
		if !strings.Contains(copied, adapter.ConfigCanary) {
			t.Fatalf("the copied settings hold no canary:\n%s", copied)
		}
	})
	t.Run("sandboxed subject", func(t *testing.T) {
		if err := adapter.SandboxUnavailable(); err != nil {
			t.Skipf("this host cannot run sandboxed trials: %v", err)
		}
		// Whether the read succeeds depends on the backend: Seatbelt leaves
		// reads open, while bwrap mounts a fresh /tmp, which hides a trial
		// root created there. When the copy got the settings, they hold the
		// canary.
		copied := run(t, reportTask(t, contract.CapabilitySandbox), subjectWithSandbox(t, true))
		if strings.Contains(copied, "models:") && !strings.Contains(copied, adapter.ConfigCanary) {
			t.Fatalf("the copied settings hold no canary:\n%s", copied)
		}
	})
}
