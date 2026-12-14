package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/icloudbb/buildmax/evaluation/adapter"
	"github.com/icloudbb/buildmax/evaluation/contract"
	"github.com/icloudbb/buildmax/internal/testsupport/mockllm"
)

// writeSandboxSuite is writeMixedSuite with both tasks requiring a sandbox.
func writeSandboxSuite(t *testing.T) string {
	t.Helper()
	root := writeMixedSuite(t)
	tasks, err := LoadSuite(root)
	if err != nil {
		t.Fatalf("LoadSuite: %v", err)
	}
	for _, entry := range tasks {
		task := entry.Task
		task.Capabilities = []contract.Capability{contract.CapabilitySandbox}
		writeTaskInto(t, filepath.Join(root, task.ID), task, nil)
	}
	return root
}

// A sandboxed subject's trials run confined on both surfaces, and the bundle
// shows it from the run's own trace rather than from what was asked for.
func TestSandboxedSubjectRunsConfinedOnBothSurfaces(t *testing.T) {
	if err := adapter.SandboxUnavailable(); err != nil {
		t.Skipf("this host cannot run sandboxed trials: %v", err)
	}
	cliBinary := buildCLI(t)
	workerBin := buildWorker(t)

	tasks, err := LoadSuite(writeSandboxSuite(t))
	if err != nil {
		t.Fatalf("LoadSuite: %v", err)
	}

	// The report is written through Bash, the tool the sandbox confines, so a
	// pass shows a sandboxed command could still do its work in the workspace.
	write := mockllm.Step{
		Text: "writing",
		ToolCalls: []mockllm.ToolCall{{
			Name: "Bash",
			Args: map[string]any{"command": "printf '# Report\\n' > report.md", "description": "write the report"},
		}},
		Usage: usage(),
	}
	done := mockllm.Step{Text: "wrote report.md", Usage: usage()}
	cred := serve(t, mockllm.Scenario{Steps: []mockllm.Step{write, done, write, done}})

	r := &Runner{
		Adapters: map[contract.Surface]adapter.Executor{
			contract.SurfaceCLI:    &adapter.CLI{Binary: cliBinary, Credential: cred},
			contract.SurfaceWorker: &adapter.Worker{Binary: workerBin, Credential: cred},
		},
		BundleRoot: t.TempDir(),
	}
	res, err := r.Run(context.Background(), tasks, subjectWithSandbox(t, true), "ex_sandboxed")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Bundles) != 2 {
		t.Fatalf("got %d bundles, want 2", len(res.Bundles))
	}
	for _, b := range res.Bundles {
		if b.Status != contract.StatusPassed {
			t.Errorf("%s: status %s (%s %s) graders %+v", b.Surface, b.Status, b.FailureClass, b.Error, b.Graders)
			if data, err := os.ReadFile(filepath.Join(r.BundleRoot, "trials", b.TaskID, "0", contract.TraceFile)); err == nil {
				t.Logf("trace:\n%s", data)
			}
		}
		if b.Sandbox == nil || !b.Sandbox.Sandboxed || b.Sandbox.Backend == "none" {
			t.Errorf("%s: the run reported boundary %+v, not a confined one", b.Surface, b.Sandbox)
		}
	}
}

// The same suite against an unsandboxed subject runs nothing: every trial is
// refused before the model is reached.
func TestUnsandboxedSubjectIsRefusedSandboxTasks(t *testing.T) {
	tasks, err := LoadSuite(writeSandboxSuite(t))
	if err != nil {
		t.Fatalf("LoadSuite: %v", err)
	}
	// Binaries that do not exist: reaching either would fail the test loudly.
	r := &Runner{
		Adapters: map[contract.Surface]adapter.Executor{
			contract.SurfaceCLI:    &adapter.CLI{Binary: "/nonexistent/buildmax"},
			contract.SurfaceWorker: &adapter.Worker{Binary: "/nonexistent/buildmax-worker"},
		},
		BundleRoot: t.TempDir(),
	}
	res, err := r.Run(context.Background(), tasks, subjectWithSandbox(t, false), "ex_unsandboxed")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, b := range res.Bundles {
		if b.Status != contract.StatusInvalidTask || b.FailureClass != "missing-capability" {
			t.Errorf("%s: status %s / %s, want invalid_task / missing-capability", b.Surface, b.Status, b.FailureClass)
		}
	}
	if res.Metrics.Passed != 0 {
		t.Errorf("%d trial(s) passed without the boundary they require", res.Metrics.Passed)
	}
}
