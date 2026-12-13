package plugin

import (
	"errors"
	"time"
)

// ErrEnvironmentConflict is returned when a Plugin environment already exists
// for a source run with different entries. Finalization is idempotent for
// identical entries and a conflict for different ones; it never rewrites an
// accepted revision. It mirrors the workspace checkpoint commit protocol. See
// docs/design/plugin-space-distribution.md §16.1.
var ErrEnvironmentConflict = errors.New("plugin environment conflict")

// ErrEnvironmentEmpty is returned when a revision would record no entries. An
// environment that installs nothing is the absence of a revision — the Task
// keeps deriving its set from the Agent revision and Space activation — not a
// row with an empty set.
var ErrEnvironmentEmpty = errors.New("plugin environment has no entries")

// ErrEnvironmentInvalidEntry is returned when a revision entry names an
// installer or scope outside the defined set.
var ErrEnvironmentInvalidEntry = errors.New("plugin environment entry is invalid")

// PluginEnvironment is one immutable Plugin environment revision: the exact,
// ordered set of packages a TaskRun loaded, frozen at a capability boundary.
//
// It is the durable object behind task.plugin_environment_head_id and the
// task_run base/result pointers. The materialized `buildmax-home/plugins/`
// directory is a disposable projection of this record. See
// docs/design/plugin-space-distribution.md §16 and
// docs/design/task-workspace-checkpoints.md §5.4.
type PluginEnvironment struct {
	ID              string `json:"id"`
	SpaceID         string `json:"space_id"`
	TaskID          string `json:"task_id"`
	SourceTaskRunID string `json:"source_task_run_id"`
	// BaseEnvironmentID chains a revision to the one it extends, nil for the
	// first revision a Task records. It is the environment counterpart of a
	// workspace checkpoint's base.
	BaseEnvironmentID *string            `json:"base_environment_id,omitempty"`
	Entries           []EnvironmentEntry `json:"entries"`
	CreatedAt         time.Time          `json:"created_at"`
}

// EnvironmentEntry is one plugin fixed into a revision.
//
// Name, version, and digest are the same identity a Pin carries; the digest is
// the content-addressed package reference. Source, installer, and scope are the
// provenance a revision records that a Pin does not, because a Pin is only what
// a worker needs to materialize while a revision is the durable audit of what
// was loaded and why.
type EnvironmentEntry struct {
	PluginName string         `json:"plugin_name"`
	Version    string         `json:"version"`
	Digest     string         `json:"digest"`
	Source     ReleaseSource  `json:"source"`
	Installer  EntryInstaller `json:"installer"`
	Scope      EntryScope     `json:"scope"`
	// AddedBy and AddedInTaskRunID say who an autonomous entry acted for and
	// which run staged it: the Task's initiating principal and that run. Empty
	// on a baseline entry, which the Agent revision and Space explain.
	AddedBy          string `json:"added_by,omitempty"`
	AddedInTaskRunID string `json:"added_in_task_run_id,omitempty"`
	// Uploaded is true for a package the run uploaded rather than a catalog
	// release: it lives in the uploaded-package store under its digest, and
	// each later run loads it only while the space still allows uploads.
	Uploaded bool `json:"uploaded,omitempty"`
}

// EntryInstaller says how an entry entered the revision.
type EntryInstaller string

const (
	// EntryInstallerBaseline is an entry derived from the Agent revision and the
	// Space activation, the set a run would have loaded with no autonomous
	// install.
	EntryInstallerBaseline EntryInstaller = "baseline"
	// EntryInstallerAutonomous is an entry a running Agent acquired at Task
	// scope. It is labelled so a revision reads as the history it is.
	EntryInstallerAutonomous EntryInstaller = "autonomous"
)

// EntryScope is the scope an entry was declared at.
type EntryScope string

const (
	// EntryScopeSpace is the baseline scope: the entry comes from a Space
	// activation the whole Space shares.
	EntryScopeSpace EntryScope = "space"
	// EntryScopeTask is an entry that improves one Task's capability without
	// changing the Agent's other uses. See
	// docs/design/plugin-space-distribution.md §16.
	EntryScopeTask EntryScope = "task"
)

// ValidEntryInstaller reports whether i is a defined installer.
func ValidEntryInstaller(i EntryInstaller) bool {
	return i == EntryInstallerBaseline || i == EntryInstallerAutonomous
}

// ValidEntryScope reports whether s is a defined scope.
func ValidEntryScope(s EntryScope) bool {
	return s == EntryScopeSpace || s == EntryScopeTask
}

// Pin reduces an entry to what materialization needs: which package and the
// digest to verify it against. A worker receives Pins, never the revision's
// provenance.
func (e EnvironmentEntry) Pin() Pin {
	return Pin{PluginName: e.PluginName, Version: e.Version, Digest: e.Digest}
}

// CreateEnvironmentInput records one immutable revision. The entries are the
// ordered set the source run committed; the store validates them and freezes
// the record.
type CreateEnvironmentInput struct {
	SpaceID           string
	TaskID            string
	SourceTaskRunID   string
	BaseEnvironmentID *string
	Entries           []EnvironmentEntry
}

// TaskAdditions are the entries a revision carries for its Task alone: what
// agents added, as opposed to the baseline a run re-resolves from its Agent and
// Space every time.
func (e *PluginEnvironment) TaskAdditions() []EnvironmentEntry {
	if e == nil {
		return nil
	}
	var out []EnvironmentEntry
	for _, entry := range e.Entries {
		if entry.Scope == EntryScopeTask {
			out = append(out, entry)
		}
	}
	return out
}

// NextEnvironmentEntries is what the revision a run commits records: the
// baseline it loaded, then the Task additions it carried from its base, then
// the ones it staged. Nil means the run staged nothing, so it commits no
// revision and the Task keeps its head.
//
// A loaded pin matching a carried addition exactly is that addition; every
// other loaded pin is baseline. A staged entry naming a plugin already present
// is dropped: the run that staged it was told the plugin was already loaded.
func NextEnvironmentEntries(loaded []Pin, base *PluginEnvironment, staged []EnvironmentEntry) []EnvironmentEntry {
	if len(staged) == 0 {
		return nil
	}
	carried := map[Pin]EnvironmentEntry{}
	for _, entry := range base.TaskAdditions() {
		carried[entry.Pin()] = entry
	}
	var baseline, additions []EnvironmentEntry
	named := map[string]bool{}
	for _, pin := range loaded {
		named[pin.PluginName] = true
		if entry, ok := carried[pin]; ok {
			additions = append(additions, entry)
			continue
		}
		baseline = append(baseline, EnvironmentEntry{
			PluginName: pin.PluginName, Version: pin.Version, Digest: pin.Digest,
			Installer: EntryInstallerBaseline, Scope: EntryScopeSpace,
		})
	}
	var added bool
	for _, entry := range staged {
		if named[entry.PluginName] {
			continue
		}
		named[entry.PluginName] = true
		additions = append(additions, entry)
		added = true
	}
	if !added {
		return nil
	}
	return append(baseline, additions...)
}
