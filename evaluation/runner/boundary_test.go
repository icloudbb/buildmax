package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/icloudbb/buildmax/evaluation/adapter"
	"github.com/icloudbb/buildmax/evaluation/contract"
)

// stubExecutor stands in for an adapter whose run reported a given sandbox
// boundary, so the runner's own checks can be exercised without a model.
type stubExecutor struct {
	t        *testing.T
	boundary string // a sandbox_boundary trace line; empty writes no trace
	calls    int
}

func (s *stubExecutor) Describe() (contract.Surface, int) { return contract.SurfaceCLI, 1 }

func (s *stubExecutor) Run(_ context.Context, tr adapter.Trial, bundleRoot string) (adapter.Result, error) {
	s.calls++
	trialDir, err := contract.TrialDir(bundleRoot, tr.Task.ID, tr.Index)
	if err != nil {
		return adapter.Result{}, err
	}
	if err := os.MkdirAll(trialDir, 0o755); err != nil {
		return adapter.Result{}, err
	}
	workspace := s.t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "report.md"), []byte("# Report\n"), 0o644); err != nil {
		return adapter.Result{}, err
	}
	bundle := contract.TrialBundle{
		TrialID: tr.TrialID, ExperimentID: tr.ExperimentID, TaskID: tr.Task.ID,
		TaskVersion: tr.Task.Version, Suite: tr.Task.Suite, SubjectID: tr.Subject.ID,
		Index: tr.Index, Domain: tr.Task.Domain, Surface: contract.SurfaceCLI,
		Retention: contract.RetentionBounded,
	}
	if s.boundary != "" {
		trace := `{"type":"run_start"}` + "\n" + s.boundary + "\n"
		if err := os.WriteFile(filepath.Join(trialDir, contract.TraceFile), []byte(trace), 0o644); err != nil {
			return adapter.Result{}, err
		}
		bundle.TracePath = contract.TraceFile
	}
	return adapter.Result{Bundle: bundle, Gradable: true, Workspace: workspace, TrialDir: trialDir}, nil
}

func subjectWithSandbox(t *testing.T, sandboxed bool) contract.SubjectManifest {
	t.Helper()
	subject := subjectNamed(t, "candidate")
	subject.Policy.Sandboxed = &sandboxed
	if sandboxed {
		subject.Policy.SandboxMode = "auto_allow"
	}
	subject, err := subject.WithID()
	if err != nil {
		t.Fatalf("subject: %v", err)
	}
	return subject
}

func loadReportTask(t *testing.T, capabilities ...contract.Capability) []TaskEntry {
	t.Helper()
	task := validTask()
	task.Capabilities = capabilities
	task.Graders = []contract.GraderRef{{
		Name: "files", Version: 1, Kind: contract.GraderDeterministic, Required: true,
		Config: []byte(`{"exists":["report.md"]}`),
	}}
	entry, err := LoadTask(writeTaskDir(t, task, map[string]string{"state/notes.txt": "raw notes\n"}))
	if err != nil {
		t.Fatalf("LoadTask: %v", err)
	}
	return []TaskEntry{entry}
}

func runStub(t *testing.T, stub *stubExecutor, tasks []TaskEntry, subject contract.SubjectManifest) contract.TrialBundle {
	t.Helper()
	r := &Runner{
		Adapters:   map[contract.Surface]adapter.Executor{contract.SurfaceCLI: stub},
		BundleRoot: t.TempDir(),
	}
	res, err := r.Run(context.Background(), tasks, subject, "ex_boundary")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Bundles) != 1 {
		t.Fatalf("got %d bundles, want 1", len(res.Bundles))
	}
	// What the caller sees must be what was written, or a later report would
	// read a different trial than the one summarized here.
	stored, err := contract.ReadBundles(r.BundleRoot)
	if err != nil || len(stored) != 1 || stored[0].Status != res.Bundles[0].Status {
		t.Fatalf("stored bundles %+v (err %v) disagree with the result", stored, err)
	}
	return res.Bundles[0]
}

const (
	confinedBoundary   = `{"type":"sandbox_boundary","sandboxed":true,"backend":"seatbelt","sandbox_mode":"auto_allow"}`
	unconfinedBoundary = `{"type":"sandbox_boundary","sandboxed":false,"backend":"none"}`
)

func TestRunnerRefusesATaskTheSubjectCannotSatisfy(t *testing.T) {
	stub := &stubExecutor{t: t, boundary: unconfinedBoundary}
	bundle := runStub(t, stub, loadReportTask(t, contract.CapabilitySandbox), subjectWithSandbox(t, false))

	if stub.calls != 0 {
		t.Errorf("the executor ran %d time(s) for a task the subject cannot satisfy", stub.calls)
	}
	if bundle.Status != contract.StatusInvalidTask || bundle.FailureClass != "missing-capability" {
		t.Errorf("status %s / %s, want invalid_task / missing-capability", bundle.Status, bundle.FailureClass)
	}
	if !strings.Contains(bundle.Error, "sandbox") {
		t.Errorf("error %q does not name the missing capability", bundle.Error)
	}
	// A refused trial is a harness fault, never a score against the subject.
	if bundle.Status.Scored() || !bundle.Status.HarnessFault() {
		t.Errorf("status %s would count against the subject", bundle.Status)
	}
}

func TestRunnerGradesATrialWhoseBoundaryMatchesTheSubject(t *testing.T) {
	tests := []struct {
		name      string
		sandboxed bool
		boundary  string
	}{
		{"sandboxed", true, confinedBoundary},
		{"unsandboxed", false, unconfinedBoundary},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var caps []contract.Capability
			if tt.sandboxed {
				caps = append(caps, contract.CapabilitySandbox)
			}
			stub := &stubExecutor{t: t, boundary: tt.boundary}
			bundle := runStub(t, stub, loadReportTask(t, caps...), subjectWithSandbox(t, tt.sandboxed))
			if bundle.Status != contract.StatusPassed {
				t.Fatalf("status %s (%s), want passed", bundle.Status, bundle.Error)
			}
			if bundle.Sandbox == nil || bundle.Sandbox.Sandboxed != tt.sandboxed {
				t.Errorf("bundle records boundary %+v, want sandboxed=%t", bundle.Sandbox, tt.sandboxed)
			}
		})
	}
}

func TestRunnerRefusesToGradeARunOutsideTheSubjectBoundary(t *testing.T) {
	tests := []struct {
		name      string
		sandboxed bool
		boundary  string
		want      string
	}{
		// The case the check exists for: a subject credited with a sandbox it
		// never had.
		{"stated sandbox, ran unconfined", true, unconfinedBoundary, "sandboxed=false"},
		{"stated sandbox, no boundary reported", true, "", "no sandbox boundary"},
		{"stated sandbox, other mode", true,
			`{"type":"sandbox_boundary","sandboxed":true,"backend":"seatbelt","sandbox_mode":"regular"}`, "mode"},
		// The reverse misattributes just as much.
		{"stated none, ran confined", false, confinedBoundary, "sandboxed=true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubExecutor{t: t, boundary: tt.boundary}
			bundle := runStub(t, stub, loadReportTask(t), subjectWithSandbox(t, tt.sandboxed))
			if bundle.Status != contract.StatusInfrastructureError || bundle.FailureClass != "sandbox-mismatch" {
				t.Fatalf("status %s / %s, want infrastructure_error / sandbox-mismatch", bundle.Status, bundle.FailureClass)
			}
			if len(bundle.Graders) != 0 {
				t.Error("graders ran on a trial measured under another boundary")
			}
			if !strings.Contains(bundle.Error, tt.want) {
				t.Errorf("error %q does not mention %q", bundle.Error, tt.want)
			}
		})
	}
}

func TestRunnerDoesNotHoldASubjectWithoutAPolicyToOne(t *testing.T) {
	// A subject that states nothing makes no claim to check, which is how a
	// manifest from before the policy was recorded still runs.
	stub := &stubExecutor{t: t, boundary: confinedBoundary}
	bundle := runStub(t, stub, loadReportTask(t), subjectNamed(t, "candidate"))
	if bundle.Status != contract.StatusPassed {
		t.Errorf("status %s (%s), want passed", bundle.Status, bundle.Error)
	}
}
