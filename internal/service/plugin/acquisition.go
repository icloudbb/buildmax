package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreaudit "github.com/icloudbb/buildmax/internal/core/audit"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// Task-scoped acquisition: a running agent adding a plugin to its own Task.
// The run never changes what it loaded; the addition is staged on the run,
// committed with its successful result, and loaded by the Task's next run.
// See docs/design/plugin-space-distribution.md §16.

// ErrAcquisitionOff means the space has not let its runs add plugins.
var ErrAcquisitionOff = errors.New("this space does not let a running agent add plugins to its Task; a space admin can allow it in the space's plugin settings")

// ErrAdditionUnavailable means a Task addition a run is based on has left the
// space's activation ceiling since it was staged.
var ErrAdditionUnavailable = errors.New("a plugin this Task added is no longer available in this space")

// ErrHandoffInWorkflowStep means a Workflow step's run asked to hand off. Its
// Workflow run decides what follows each of its runs, so the Server never
// starts one behind it.
var ErrHandoffInWorkflowStep = errors.New("a workflow step's run cannot hand off to a successor run, because its workflow decides what runs next; run the command without --handoff to stage the plugin for this Task")

// AddOutcome says what adding a plugin to a Task did.
type AddOutcome string

const (
	// AddStaged is a new addition: a later run of the Task loads it once this
	// run succeeds.
	AddStaged AddOutcome = "staged"
	// AddAlreadyStaged is a repeat of an addition this run already staged.
	AddAlreadyStaged AddOutcome = "already_staged"
	// AddAlreadyLoaded is a plugin this run already has.
	AddAlreadyLoaded AddOutcome = "already_loaded"
)

// AddToTaskInput is one run asking for a plugin for its Task.
type AddToTaskInput struct {
	SpaceID    string
	TaskRunID  string
	PluginName string
	// PrincipalID is the authority the Task runs under. An open-mode activation
	// the addition causes is attributed to it, with the run beside it.
	PrincipalID string
	// Loaded is what the run materialized, so asking for one of those adds
	// nothing.
	Loaded []coreplugin.Pin
	// Handoff asks for a successor run that loads the addition as soon as this
	// run ends successfully, instead of at the Task's next Continue.
	Handoff bool
	// WorkflowStep is true when a Workflow step dispatched the run's Task.
	WorkflowStep bool
}

// AddToTaskResult is the entry the run now has staged, or the pin it already
// loaded, and what the call did.
type AddToTaskResult struct {
	Outcome AddOutcome
	Entry   coreplugin.EnvironmentEntry
	// Activated is true when the addition activated the plugin in an open-mode
	// space, which every later run of the space can now name.
	Activated bool
	// Handoff is true when the run will hand off to a successor that loads
	// its staged additions. A plugin the run already loaded needs none.
	Handoff bool
}

// AddToTask stages a plugin from the space's activation ceiling for the run's
// Task. The space's acquisition policy is checked first: running a Task does
// not by itself grant the authority to change what the Task may use.
func (s *Service) AddToTask(ctx context.Context, in AddToTaskInput) (*AddToTaskResult, error) {
	if s.Environments == nil || s.Spaces == nil || s.Activations == nil {
		return nil, errors.New("plugin acquisition is not configured")
	}
	space, err := s.Spaces.GetSpace(ctx, in.SpaceID)
	if err != nil {
		return nil, err
	}
	if space == nil {
		return nil, apierr.ErrNotFound
	}
	if !coreplugin.NormalizeAcquisition(string(space.PluginAcquisition)).AllowsCatalog() {
		return nil, ErrAcquisitionOff
	}
	if in.Handoff && in.WorkflowStep {
		return nil, ErrHandoffInWorkflowStep
	}
	for _, pin := range in.Loaded {
		if pin.PluginName == in.PluginName {
			return &AddToTaskResult{Outcome: AddAlreadyLoaded, Entry: coreplugin.EnvironmentEntry{
				PluginName: pin.PluginName, Version: pin.Version, Digest: pin.Digest,
			}}, nil
		}
	}
	available, err := s.AvailableNamed(ctx, in.SpaceID, in.PluginName)
	if err != nil {
		return nil, err
	}
	release := available.Release
	activated := false
	if !available.Activated {
		activation, err := s.autoActivate(ctx, in.SpaceID, in.PluginName, in.PrincipalID, in.TaskRunID)
		if err != nil {
			return nil, err
		}
		// Another writer may have activated it first; the pin is the answer.
		if activation.Version != release.Version {
			pinned, err := s.Catalog.GetPluginRelease(ctx, activation.PluginName, activation.Version)
			if err != nil {
				return nil, err
			}
			if pinned == nil {
				return nil, apierr.ErrNotFound
			}
			release = *pinned
		}
		activated = true
	}
	entry := coreplugin.EnvironmentEntry{
		PluginName:       release.PluginName,
		Version:          release.Version,
		Digest:           release.Digest,
		Source:           release.Source,
		Installer:        coreplugin.EntryInstallerAutonomous,
		Scope:            coreplugin.EntryScopeTask,
		AddedBy:          in.PrincipalID,
		AddedInTaskRunID: in.TaskRunID,
	}
	staged, added, err := s.Environments.StageTaskRunPluginEntry(ctx, in.TaskRunID, entry, in.Handoff)
	if err != nil {
		return nil, err
	}
	if !added {
		return &AddToTaskResult{Outcome: AddAlreadyStaged, Entry: *staged, Activated: activated, Handoff: in.Handoff}, nil
	}
	s.Audit.Record(ctx, coreaudit.Event{
		SpaceID:    in.SpaceID,
		ActorType:  coreaudit.ActorUser,
		ActorID:    in.PrincipalID,
		TaskRunID:  in.TaskRunID,
		Action:     coreaudit.PluginTaskAdded,
		TargetType: "plugin",
		TargetID:   releaseTarget(entry.PluginName, entry.Version),
		Detail:     releaseDetail(entry.PluginName, entry.Version, entry.Digest),
	})
	return &AddToTaskResult{Outcome: AddStaged, Entry: *staged, Activated: activated, Handoff: in.Handoff}, nil
}

// TaskAdditionPins resolves the Task-scoped additions a run is based on into
// the pins it loads, after the baseline it re-resolved from its Agent and
// Space. An addition the baseline already names is the baseline's.
//
// Each addition loads at the exact release it was staged at, but only while
// its plugin is still inside the space's activation ceiling: suspending an
// activation stops it the same way it stops a baseline plugin. For a catalog
// addition the acquisition policy is not rechecked: it gates asking for a
// plugin, and switching it off stops new additions without breaking Tasks that
// already depend on one. An uploaded package has no activation to suspend, so
// for it the policy is the revocation and is checked on every run. The error
// names the plugin.
func (s *Service) TaskAdditionPins(ctx context.Context, spaceID string, baseEnvironmentID *string, baseline []coreplugin.Pin) ([]coreplugin.Pin, error) {
	if baseEnvironmentID == nil || *baseEnvironmentID == "" || s.Environments == nil {
		return nil, nil
	}
	env, err := s.Environments.GetPluginEnvironment(ctx, *baseEnvironmentID)
	if err != nil {
		return nil, err
	}
	additions := env.TaskAdditions()
	if len(additions) == 0 {
		return nil, nil
	}
	named := map[string]bool{}
	for _, pin := range baseline {
		named[pin.PluginName] = true
	}
	var out []coreplugin.Pin
	for _, entry := range additions {
		if named[entry.PluginName] {
			continue
		}
		if entry.Uploaded {
			if err := s.checkUploadedAddition(ctx, spaceID, entry); err != nil {
				return nil, err
			}
			named[entry.PluginName] = true
			out = append(out, entry.Pin())
			continue
		}
		if _, err := s.AvailableNamed(ctx, spaceID, entry.PluginName); err != nil {
			return nil, fmt.Errorf("%w: %s (%v)", ErrAdditionUnavailable, entry.PluginName, err)
		}
		release, err := s.Catalog.GetPluginRelease(ctx, entry.PluginName, entry.Version)
		if err != nil {
			return nil, err
		}
		if release == nil || release.Digest != entry.Digest {
			return nil, fmt.Errorf("%w: %s@%s is no longer in the catalog", ErrAdditionUnavailable, entry.PluginName, entry.Version)
		}
		if err := checkActivatable(*release); err != nil {
			return nil, fmt.Errorf("%w: %s (%v)", ErrAdditionUnavailable, entry.PluginName, err)
		}
		named[entry.PluginName] = true
		out = append(out, entry.Pin())
	}
	return out, nil
}
