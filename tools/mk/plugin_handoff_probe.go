package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// kindPluginHandoffProbe proves Task-scoped plugin acquisition on a real
// cluster (docs/design/plugin-space-distribution.md §16.1): a worker run's
// Agent runs `buildmax plugin add` through its Bash tool and the run bridge,
// and the addition reaches the Task's next run as an exact pin.
//
// Two Tasks, because Retry repeats a Task's latest run and a handoff makes the
// successor the latest:
//   - with --handoff, the server starts a successor that loads the plugin;
//   - without it, a Retry of the adding run reconstructs that run's base
//     (no plugin), while a Continue loads the plugin.
//
// The mock model answers the run's first turn with the Bash call and every
// later turn with text, so each run ends SUCCEEDED on its own.
func kindPluginHandoffProbe() error {
	fmt.Println("Probing Task-scoped plugin acquisition and handoff...")
	target := kindSmokeTarget()
	ctx := context.Background()
	client := &http.Client{Timeout: 30 * time.Second}

	token, spaceID, err := smokeSignIn(ctx, client, target, pluginHandoffProbeEmail)
	if err != nil {
		return err
	}
	if err := ensureProbePlugin(ctx, client, target, spaceID, token); err != nil {
		return err
	}
	space := target.apiBase + "/api/spaces/" + url.PathEscape(spaceID)
	if err := setPluginAcquisition(ctx, client, space, token, "catalog"); err != nil {
		return err
	}
	// Leave the space as every other one is: running agents add nothing.
	defer func() { _ = setPluginAcquisition(ctx, client, space, token, "off") }()

	var agent struct {
		ID string `json:"id"`
	}
	if err := requestJSON(ctx, client, http.MethodPost, space+"/agents", token,
		map[string]string{"name": "Plugin handoff probe", "instructions": "Answer briefly."}, &agent, http.StatusCreated); err != nil {
		return fmt.Errorf("create the probe agent: %w", err)
	}
	p := handoffProbe{ctx: ctx, client: client, target: target, space: space, token: token, agentID: agent.ID}
	if err := p.handoff(); err != nil {
		return err
	}
	if err := p.retryAndContinue(); err != nil {
		return err
	}
	if err := setPluginAcquisition(ctx, client, space, token, "any"); err != nil {
		return err
	}
	if err := p.uploadedPackage(); err != nil {
		return err
	}
	fmt.Println("  plugin handoff: a successor loads the added plugin; Retry does not, Continue does; an uploaded package loads by its digest")
	return nil
}

const (
	pluginHandoffProbeEmail = "plugin-handoff-probe@buildmax.local"
	// pluginHandoffProbePlugin is one of the repository's sample plugins, at
	// the version its plugin.yaml declares.
	pluginHandoffProbePlugin  = "docs-smith"
	pluginHandoffProbeVersion = "1.0.0"
	pluginHandoffRunDeadline  = 4 * time.Minute
	// pluginUploadProbePlugin is a package the Agent builds in its workspace,
	// a name no catalog plugin uses. The bytes are identical on every rerun,
	// so a rerun also exercises storing a digest once.
	pluginUploadProbePlugin  = "probe-own-tools"
	pluginUploadProbeVersion = "0.1.0"
)

// pluginUploadProbeCommand builds the package inside the run's workspace, the
// sandbox's one writable root, and adds it with a handoff.
const pluginUploadProbeCommand = "mkdir -p own-plugin/skills/probe && " +
	"printf 'name: " + pluginUploadProbePlugin + "\\nversion: " + pluginUploadProbeVersion + "\\n' > own-plugin/plugin.yaml && " +
	"printf '# probe\\n' > own-plugin/skills/probe/SKILL.md && " +
	"buildmax plugin add --path own-plugin --handoff"

// ensureProbePlugin publishes the sample plugin and activates it in the
// probe's space, so a curated space's ceiling holds it. Publishing needs
// System Administrator authority, which the probe account is granted.
func ensureProbePlugin(ctx context.Context, client *http.Client, target smokeTarget, spaceID, token string) error {
	if out, err := target.admin("admin", "grant", pluginHandoffProbeEmail); err != nil && !strings.Contains(out, "already holds") {
		return fmt.Errorf("grant sysadmin to %s: %w\n%s", pluginHandoffProbeEmail, err, out)
	}
	root, err := moduleRoot()
	if err != nil {
		return err
	}
	for _, sp := range samplePlugins {
		if sp.name != pluginHandoffProbePlugin {
			continue
		}
		if err := ensurePluginEntry(ctx, client, target, token, sp.name, sp.displayName, sp.description); err != nil {
			return fmt.Errorf("reserve %s: %w", sp.name, err)
		}
		if _, err := publishPluginRelease(ctx, client, target, token, sp.name, filepath.Join(root, "sample-plugins", sp.name)); err != nil {
			return fmt.Errorf("publish %s: %w", sp.name, err)
		}
		return ensurePluginActivation(ctx, client, target, spaceID, token, sp.name)
	}
	return fmt.Errorf("%s is not among the sample plugins", pluginHandoffProbePlugin)
}

func setPluginAcquisition(ctx context.Context, client *http.Client, space, token, value string) error {
	if err := requestJSON(ctx, client, http.MethodPut, space+"/plugin-acquisition", token,
		map[string]string{"acquisition": value}, nil, http.StatusOK); err != nil {
		return fmt.Errorf("set the space's plugin acquisition to %s: %w", value, err)
	}
	return nil
}

type handoffProbe struct {
	ctx     context.Context
	client  *http.Client
	target  smokeTarget
	space   string
	token   string
	agentID string
}

// probeRun is the slice of a TaskRun the probe asserts on.
type probeRun struct {
	ID                      string  `json:"id"`
	Status                  string  `json:"status"`
	TriggerSource           string  `json:"trigger_source"`
	PreviousTaskRunID       *string `json:"previous_task_run_id"`
	RetryOfTaskRunID        *string `json:"retry_of_task_run_id"`
	PluginHandoff           bool    `json:"plugin_handoff"`
	PluginEnvironmentBaseID *string `json:"plugin_environment_base_id"`
	PluginEnvironmentStatus string  `json:"plugin_environment_status"`
	ErrorMessage            *string `json:"error_message"`
	PluginPins              []struct {
		PluginName string `json:"plugin_name"`
		Version    string `json:"version"`
	} `json:"plugin_pins"`
}

func (r probeRun) loads(name, version string) bool {
	for _, pin := range r.PluginPins {
		if pin.PluginName == name && pin.Version == version {
			return true
		}
	}
	return false
}

func (r probeRun) describe() string {
	return fmt.Sprintf("run %s %s (trigger %q, pins %+v, environment %q, error %q)",
		r.ID, r.Status, r.TriggerSource, r.PluginPins, r.PluginEnvironmentStatus, stringValue(r.ErrorMessage))
}

// handoff: the adding run succeeds without the plugin and hands off; the
// successor continues it with the plugin pinned.
func (p handoffProbe) handoff() error {
	marker := probeMarker("handoff")
	taskID, err := p.startAddingTask(marker, "buildmax plugin add "+pluginHandoffProbePlugin+" --handoff")
	if err != nil {
		return err
	}
	runs, err := p.waitForRuns(taskID, 2)
	if err != nil {
		return fmt.Errorf("the handoff: %w", err)
	}
	first, successor := runs[0], runs[1]
	if first.Status != "SUCCEEDED" || !first.PluginHandoff || first.loads(pluginHandoffProbePlugin, pluginHandoffProbeVersion) {
		return fmt.Errorf("the adding run should succeed, ask to hand off, and not load the plugin itself: %s", first.describe())
	}
	if first.PluginEnvironmentStatus != "committed" {
		return fmt.Errorf("the adding run's environment was not committed with its result: %s", first.describe())
	}
	if successor.Status != "SUCCEEDED" || successor.TriggerSource != "plugin_handoff" ||
		successor.PreviousTaskRunID == nil || *successor.PreviousTaskRunID != first.ID ||
		!successor.loads(pluginHandoffProbePlugin, pluginHandoffProbeVersion) {
		return fmt.Errorf("the successor should continue the adding run with %s %s pinned: %s",
			pluginHandoffProbePlugin, pluginHandoffProbeVersion, successor.describe())
	}
	// The command's own words, as the Agent read them: proof it ran through
	// the bridge rather than the run ending some other way.
	return p.toolResultSaid(marker, "Added "+pluginHandoffProbePlugin+" "+pluginHandoffProbeVersion+" to this Task", "successor run")
}

// uploadedPackage: the Agent builds a package and adds it with a handoff; the
// successor's worker downloads it by its digest and loads it.
func (p handoffProbe) uploadedPackage() error {
	marker := probeMarker("upload")
	taskID, err := p.startAddingTask(marker, pluginUploadProbeCommand)
	if err != nil {
		return err
	}
	runs, err := p.waitForRuns(taskID, 2)
	if err != nil {
		return fmt.Errorf("the uploaded package: %w", err)
	}
	first, successor := runs[0], runs[1]
	if first.Status != "SUCCEEDED" || !first.PluginHandoff || first.PluginEnvironmentStatus != "committed" {
		return fmt.Errorf("the uploading run should succeed, hand off, and commit its addition: %s", first.describe())
	}
	if successor.Status != "SUCCEEDED" || successor.TriggerSource != "plugin_handoff" ||
		!successor.loads(pluginUploadProbePlugin, pluginUploadProbeVersion) {
		return fmt.Errorf("the successor should load the uploaded %s %s: %s",
			pluginUploadProbePlugin, pluginUploadProbeVersion, successor.describe())
	}
	return p.toolResultSaid(marker, "Added "+pluginUploadProbePlugin+" "+pluginUploadProbeVersion+" to this Task", "successor run")
}

// retryAndContinue: an addition without a handoff; Retry repeats the adding
// run's attempt on its own base, Continue starts from the Task's head.
func (p handoffProbe) retryAndContinue() error {
	marker := probeMarker("retry")
	taskID, err := p.startAddingTask(marker, "buildmax plugin add "+pluginHandoffProbePlugin)
	if err != nil {
		return err
	}
	runs, err := p.waitForRuns(taskID, 1)
	if err != nil {
		return fmt.Errorf("the staging run: %w", err)
	}
	adding := runs[0]
	if adding.Status != "SUCCEEDED" || adding.PluginHandoff || adding.PluginEnvironmentStatus != "committed" {
		return fmt.Errorf("the adding run should succeed and commit its addition without a handoff: %s", adding.describe())
	}
	// No successor follows an addition without --handoff.
	time.Sleep(5 * time.Second)
	if again, err := p.listRuns(taskID); err != nil {
		return err
	} else if len(again) != 1 {
		return fmt.Errorf("an addition without --handoff started %d runs, want 1", len(again))
	}
	if err := p.toolResultSaid(marker, "Added "+pluginHandoffProbePlugin, "next run loads it"); err != nil {
		return err
	}

	taskURL := p.space + "/tasks/" + url.PathEscape(taskID)
	if err := requestJSON(p.ctx, p.client, http.MethodPost, taskURL+"/retry", p.token, nil, nil, http.StatusCreated); err != nil {
		return fmt.Errorf("retry the adding run: %w", err)
	}
	runs, err = p.waitForRuns(taskID, 2)
	if err != nil {
		return fmt.Errorf("the retry: %w", err)
	}
	retry := runs[1]
	if retry.Status != "SUCCEEDED" || retry.RetryOfTaskRunID == nil || *retry.RetryOfTaskRunID != adding.ID ||
		retry.loads(pluginHandoffProbePlugin, pluginHandoffProbeVersion) || !sameID(retry.PluginEnvironmentBaseID, adding.PluginEnvironmentBaseID) {
		return fmt.Errorf("the retry should repeat the adding run on its base, without the plugin: %s (adding run base %q)",
			retry.describe(), stringValue(adding.PluginEnvironmentBaseID))
	}

	if err := requestJSON(p.ctx, p.client, http.MethodPost, taskURL+"/runs", p.token,
		map[string]string{"input": "Continue with the plugin.", "idempotency_key": marker + "-continue"}, nil, http.StatusCreated); err != nil {
		return fmt.Errorf("continue the task: %w", err)
	}
	runs, err = p.waitForRuns(taskID, 3)
	if err != nil {
		return fmt.Errorf("the continue: %w", err)
	}
	if next := runs[2]; next.Status != "SUCCEEDED" || !next.loads(pluginHandoffProbePlugin, pluginHandoffProbeVersion) {
		return fmt.Errorf("a Continue should load %s %s from the Task's head: %s", pluginHandoffProbePlugin, pluginHandoffProbeVersion, next.describe())
	}
	return nil
}

// startAddingTask creates an Agent Task whose first model turn the mock
// answers with the Bash command. It arms after the create, because creating
// the Task generates its title with a model call that carries the same input.
func (p handoffProbe) startAddingTask(marker, command string) (string, error) {
	var task struct {
		ID string `json:"id"`
	}
	if err := requestJSON(p.ctx, p.client, http.MethodPost, p.space+"/agents/"+url.PathEscape(p.agentID)+"/tasks", p.token,
		map[string]string{"input": marker + " Add the docs plugin."}, &task, http.StatusCreated); err != nil {
		return "", fmt.Errorf("create the probe task: %w", err)
	}
	var before []fxModelCall
	if err := requestJSON(p.ctx, p.client, http.MethodGet, p.target.llmControlRequestsURL, "", nil, &before, http.StatusOK); err != nil {
		return "", err
	}
	release, err := armFixtureToolCall(p.ctx, p.client, p.target, "Bash", map[string]any{"command": command}, marker)
	if err != nil {
		return "", err
	}
	defer release()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		var after []fxModelCall
		if err := requestJSON(p.ctx, p.client, http.MethodGet, p.target.llmControlRequestsURL, "", nil, &after, http.StatusOK); err != nil {
			return "", err
		}
		if modelCalledWith(after, len(before), marker) {
			return task.ID, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("the probe task's worker made no model call within 3m")
		}
		time.Sleep(2 * time.Second)
	}
}

// waitForRuns polls the Task's runs, oldest first, until it has want of them
// and the last has ended. The Task's own status is no guide here: it reads
// SUCCEEDED for the moment between a run ending and its successor appearing.
func (p handoffProbe) waitForRuns(taskID string, want int) ([]probeRun, error) {
	deadline := time.Now().Add(pluginHandoffRunDeadline)
	for {
		runs, err := p.listRuns(taskID)
		if err != nil {
			return nil, err
		}
		if len(runs) > want {
			return nil, fmt.Errorf("the task has %d runs, want %d", len(runs), want)
		}
		if len(runs) == want && isTerminalSmokeStatus(runs[want-1].Status) {
			return runs, nil
		}
		if len(runs) > 0 && len(runs) < want && runs[len(runs)-1].Status != "SUCCEEDED" && isTerminalSmokeStatus(runs[len(runs)-1].Status) {
			return nil, fmt.Errorf("%s, so no later run will follow", runs[len(runs)-1].describe())
		}
		if time.Now().After(deadline) {
			last := "no runs"
			if len(runs) > 0 {
				last = runs[len(runs)-1].describe()
			}
			return nil, fmt.Errorf("the task did not reach %d settled runs within %s (%d so far; last %s)", want, pluginHandoffRunDeadline, len(runs), last)
		}
		time.Sleep(2 * time.Second)
	}
}

func (p handoffProbe) listRuns(taskID string) ([]probeRun, error) {
	var out struct {
		Runs []probeRun `json:"runs"`
	}
	err := requestJSON(p.ctx, p.client, http.MethodGet, p.space+"/tasks/"+url.PathEscape(taskID)+"/runs", p.token, nil, &out, http.StatusOK)
	return out.Runs, err
}

// toolResultSaid checks that a model call of this Task carried the command's
// output: the mock records every request, and the Agent's next turn sends the
// Bash result back.
func (p handoffProbe) toolResultSaid(marker string, wants ...string) error {
	var calls []fxModelCall
	if err := requestJSON(p.ctx, p.client, http.MethodGet, p.target.llmControlRequestsURL, "", nil, &calls, http.StatusOK); err != nil {
		return err
	}
	for _, c := range calls {
		if !bytes.Contains(c.Body, []byte(marker)) {
			continue
		}
		found := true
		for _, w := range wants {
			if !bytes.Contains(c.Body, []byte(w)) {
				found = false
				break
			}
		}
		if found {
			return nil
		}
	}
	return fmt.Errorf("no model call of the probe task carried the plugin add output %q", wants)
}

func probeMarker(kind string) string {
	return "[plugin " + kind + " probe " + strconv.FormatInt(time.Now().UnixNano(), 36) + "]"
}

func sameID(a, b *string) bool { return stringValue(a) == stringValue(b) }
