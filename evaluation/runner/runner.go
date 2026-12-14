package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/icloudbb/buildmax/evaluation/adapter"
	"github.com/icloudbb/buildmax/evaluation/contract"
	"github.com/icloudbb/buildmax/evaluation/grader"
	"github.com/icloudbb/buildmax/evaluation/trace"
)

// DefaultResamples is how many bootstrap draws a comparison takes. Two thousand
// is enough for a stable 95% percentile interval at the task counts a suite
// realistically holds, and cheap next to running the trials themselves.
const DefaultResamples = 2000

// Runner executes an experiment against one subject.
type Runner struct {
	// Adapters maps each surface to the executor that runs it. A suite may hold
	// tasks for more than one surface, and a task states the surface it
	// measures, so dispatch is per task rather than per experiment.
	Adapters map[contract.Surface]adapter.Executor
	Graders  grader.Registry
	// BundleRoot is where trial evidence is written.
	BundleRoot string
	// Trials overrides each task's own repetition count when higher. Section 12
	// estimates pass@1 from independent attempts, so raising it is how a
	// scheduled run buys a tighter interval than a pull-request run needs.
	Trials int
	// KeepFailures leaves the temporary workspace of a failed trial in place so
	// a contributor can look at it. The bundle records where.
	KeepFailures bool
	// Progress receives one line per finished trial. Nil discards them.
	Progress func(string)
}

// Result is one subject's outcome across a suite.
type Result struct {
	Subject  contract.SubjectManifest
	Bundles  []contract.TrialBundle
	Outcomes TaskOutcomes
	Metrics  contract.SuiteMetrics
}

// Run executes every task the given number of times and returns the subject's
// result. It writes each trial's bundle under BundleRoot as it goes, so an
// interrupted experiment leaves the evidence it already gathered.
func (r *Runner) Run(ctx context.Context, tasks []TaskEntry, subject contract.SubjectManifest, experimentID string) (Result, error) {
	if len(r.Adapters) == 0 {
		return Result{}, fmt.Errorf("runner has no adapters")
	}
	// Every surface the suite needs is checked before the first trial. A task
	// whose surface has no adapter cannot be measured, and discovering that
	// halfway through would leave an experiment that spent real tokens and
	// still cannot report on the dataset it names.
	for _, entry := range tasks {
		if _, ok := r.Adapters[entry.Task.Surface]; !ok {
			return Result{}, fmt.Errorf("task %s needs the %s surface, which this runner has no adapter for",
				entry.Task.ID, entry.Task.Surface)
		}
	}
	graders := r.Graders
	if graders == nil {
		graders = grader.Builtin()
	}

	var bundles []contract.TrialBundle

	for _, entry := range tasks {
		trials := entry.Task.Trials
		if trials <= 0 {
			trials = 1
		}
		if r.Trials > trials {
			trials = r.Trials
		}

		for i := 0; i < trials; i++ {
			if err := ctx.Err(); err != nil {
				// A cancelled experiment stops, but what it already wrote
				// stands: the bundles on disk are as valid as they were a
				// moment ago, and summarizing them is what lets the caller
				// report on the part that ran.
				return Summarize(subject, bundles), err
			}
			bundle, err := r.runOne(ctx, entry, subject, experimentID, i, graders)
			if err != nil {
				return Summarize(subject, bundles), err
			}
			bundles = append(bundles, bundle)

			if r.Progress != nil {
				r.Progress(fmt.Sprintf("%-40s trial %d/%d  %s", entry.Task.ID, i+1, trials, bundle.Status))
			}
		}
	}
	return Summarize(subject, bundles), nil
}

// runOne executes and grades a single attempt.
func (r *Runner) runOne(ctx context.Context, entry TaskEntry, subject contract.SubjectManifest,
	experimentID string, index int, graders grader.Registry) (contract.TrialBundle, error) {

	executor := r.Adapters[entry.Task.Surface]
	// The subject is stamped with the execution path before the trial runs. A
	// build reached through two adapters is two subjects, so a bundle that
	// named the base subject would let a CLI result and a worker result compare
	// as if they were the same configuration measured twice.
	surfaceSubject, err := subjectFor(subject, executor)
	if err != nil {
		return contract.TrialBundle{}, fmt.Errorf("task %s trial %d: %w", entry.Task.ID, index, err)
	}

	trial := adapter.Trial{
		Task:         entry.Task,
		TaskDir:      entry.Dir,
		Subject:      surfaceSubject,
		ExperimentID: experimentID,
		TrialID:      fmt.Sprintf("%s-%s-%d", experimentID, entry.Task.ID, index),
		Index:        index,
	}

	// A task asked under conditions the subject does not provide was never
	// asked at all, so it is refused before it can spend a token rather than
	// recorded as an attempt the subject failed.
	if missing := surfaceSubject.MissingCapabilities(entry.Task); len(missing) > 0 {
		bundle := refusedBundle(trial, fmt.Errorf("the subject does not provide %s", joinCapabilities(missing)))
		if _, err := contract.WriteBundle(r.BundleRoot, bundle); err != nil {
			return contract.TrialBundle{}, fmt.Errorf("task %s trial %d: %w", entry.Task.ID, index, err)
		}
		return bundle, nil
	}

	res, err := executor.Run(ctx, trial, r.BundleRoot)
	if err != nil {
		return contract.TrialBundle{}, fmt.Errorf("task %s trial %d: %w", entry.Task.ID, index, err)
	}

	bundle := res.Bundle
	if res.Gradable {
		if err := checkBoundary(&bundle, surfaceSubject, res.TrialDir); err != nil {
			// The run did not happen under the boundary the subject states, so
			// grading it would credit or blame that subject for a different
			// configuration. It is the environment's fault, not the agent's.
			bundle.Status = contract.StatusInfrastructureError
			bundle.FailureClass = "sandbox-mismatch"
			bundle.Error = err.Error()
			res.Gradable = false
		}
	}
	if res.Gradable {
		bundle.Graders = graders.GradeAll(ctx, entry.Task, grader.Input{
			Workspace: res.Workspace,
			TaskDir:   entry.Dir,
			TrialDir:  res.TrialDir,
			Bundle:    bundle,
		})
		bundle.Status = contract.DecideStatus(bundle.Graders)
	}

	// Grading has to finish before the workspace goes away, which is why
	// cleanup happens here rather than in the adapter.
	keep := r.KeepFailures && bundle.Status != contract.StatusPassed
	if keep {
		bundle.Reproduce.Note = "workspace kept at " + res.Workspace
	} else if res.Cleanup != nil {
		res.Cleanup()
	}

	if _, err := contract.WriteBundle(r.BundleRoot, bundle); err != nil {
		return contract.TrialBundle{}, fmt.Errorf("task %s trial %d: %w", entry.Task.ID, index, err)
	}
	return bundle, nil
}

// refusedBundle records a trial that was not run because the task cannot mean
// anything for this subject.
func refusedBundle(tr adapter.Trial, cause error) contract.TrialBundle {
	return contract.TrialBundle{
		TrialID:      tr.TrialID,
		ExperimentID: tr.ExperimentID,
		TaskID:       tr.Task.ID,
		TaskVersion:  tr.Task.Version,
		Suite:        tr.Task.Suite,
		SubjectID:    tr.Subject.ID,
		Index:        tr.Index,
		Domain:       tr.Task.Domain,
		Surface:      tr.Task.Surface,
		Status:       contract.StatusInvalidTask,
		FailureClass: "missing-capability",
		Error:        cause.Error(),
		StartedAt:    time.Now(),
		Retention:    contract.RetentionMetadata,
		Reproduce:    contract.Reproduction{Dataset: tr.Subject.Dataset},
	}
}

func joinCapabilities(cs []contract.Capability) string {
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = string(c)
	}
	return strings.Join(names, ", ")
}

// checkBoundary records the sandbox boundary the run reported and fails when it
// is not the one the subject states.
//
// A subject that states no sandbox policy is not checked: it makes no claim.
// One that states either value is held to it, because an unsandboxed subject
// that ran confined is as misattributed as the reverse.
func checkBoundary(bundle *contract.TrialBundle, subject contract.SubjectManifest, trialDir string) error {
	if bundle.TracePath != "" {
		observed, err := trace.SandboxBoundary(filepath.Join(trialDir, bundle.TracePath))
		if err != nil {
			return fmt.Errorf("read the run's sandbox boundary: %w", err)
		}
		bundle.Sandbox = observed
	}
	want := subject.Policy.Sandboxed
	if want == nil {
		return nil
	}
	if bundle.Sandbox == nil {
		if *want {
			return errors.New("the subject states a sandbox, but the run reported no sandbox boundary to show it was confined")
		}
		return nil
	}
	if bundle.Sandbox.Sandboxed != *want {
		return fmt.Errorf("the subject states sandboxed=%t, but the run reported sandboxed=%t (backend %q)",
			*want, bundle.Sandbox.Sandboxed, bundle.Sandbox.Backend)
	}
	if mode := subject.Policy.SandboxMode; *want && mode != "" && bundle.Sandbox.Mode != mode {
		return fmt.Errorf("the subject states sandbox mode %q, but the run reported %q", mode, bundle.Sandbox.Mode)
	}
	return nil
}

// subjectFor returns the subject as it applies to one execution path.
func subjectFor(base contract.SubjectManifest, executor adapter.Executor) (contract.SubjectManifest, error) {
	surface, version := executor.Describe()
	base.Execution = contract.ExecutionIdentity{Surface: surface, AdapterVersion: version}
	return base.WithID()
}

// addUsage accumulates a trial's consumption into a suite total. Cost is summed
// only while every trial so far could be priced: a total mixing priced and
// unpriced trials understates spend while looking exact, so the incomplete flag
// is what a reader needs rather than a larger-looking number.
func addUsage(total *contract.Usage, trial contract.Usage) {
	total.LLMCalls += trial.LLMCalls
	total.ToolCalls += trial.ToolCalls
	total.PromptTokens += trial.PromptTokens
	total.CompletionTokens += trial.CompletionTokens
	total.CacheReadTokens += trial.CacheReadTokens
	total.CacheWriteTokens += trial.CacheWriteTokens

	if trial.CostIncomplete {
		total.CostIncomplete = true
	}
	if trial.Cost == nil {
		// An unpriced trial makes the total incomplete rather than leaving it
		// unchanged, which would report the priced subset as the whole.
		if total.Cost != nil {
			total.CostIncomplete = true
		}
		return
	}
	if total.Cost == nil {
		sum := *trial.Cost
		total.Cost = &sum
		total.Currency = trial.Currency
		return
	}
	if total.Currency != trial.Currency {
		// Two currencies cannot be added. Keeping the first and flagging the
		// total is honest; converting would invent a rate.
		total.CostIncomplete = true
		return
	}
	*total.Cost += *trial.Cost
}
