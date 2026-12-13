// Package pluginwire is the wire contract for the private plugin Marketplace.
//
// It is the single definition of the shapes the server writes and the CLI
// reads, so a field can never mean one thing on one side and something else on
// the other. The entities themselves come from internal/core/plugin — what is
// here is the envelope around them, the paths, and the one header a download
// carries.
//
// Mirrors the design in docs/design/plugin-marketplace.md section 7.6.
package pluginwire

import (
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// Paths, relative to the server base URL.
const (
	// CatalogPath lists the browsable catalog.
	CatalogPath = "/api/plugins"
	// PluginPath is one entry and everything published under it.
	PluginPath = "/api/plugins/%s"
	// DownloadPath streams one release's bytes.
	DownloadPath = "/api/plugins/%s/releases/%s/download"

	// AdminCatalogPath lists every entry, archived included, and creates one.
	AdminCatalogPath = "/api/admin/plugins"
	// AdminReleasesPath lists a plugin's releases and publishes a new one.
	AdminReleasesPath = "/api/admin/plugins/%s/releases"
	// AdminReleaseStatePath sets a release's stored state; withdrawal is the
	// only transition today. See the route conventions in docs/contribute/architecture/server.md
	AdminReleaseStatePath = "/api/admin/plugins/%s/releases/%s/state"
	// AdminPluginStatePath sets an entry's stored `archived` flag, retiring or
	// restoring it.
	AdminPluginStatePath = "/api/admin/plugins/%s/state"
)

// DigestHeader carries a release's digest with its bytes, so a client verifies
// what it received without a second request.
const DigestHeader = "X-Buildmax-Digest"

// Query parameters.
const (
	// QueryAllowYanked acknowledges that a withdrawn release is being
	// downloaded on purpose.
	QueryAllowYanked = "allow_yanked"
	// The publisher's claim about the checkout the bytes were packed from.
	// The server cannot verify any of it, so it is recorded as a claim.
	QuerySourceRemote = "source_remote"
	QuerySourceCommit = "source_commit"
	QuerySourceBranch = "source_branch"
	QuerySourceDirty  = "source_dirty"
)

// CatalogResponse is the browsable catalog.
type CatalogResponse struct {
	Plugins []coreplugin.Plugin `json:"plugins"`
}

// PluginResponse is one entry and everything published under it.
//
// Releases includes withdrawn ones, marked. Hiding them would make an
// exact-version recovery impossible to discover, and choosing between releases
// needs the client's own version anyway.
type PluginResponse struct {
	Plugin   coreplugin.Plugin    `json:"plugin"`
	Releases []coreplugin.Release `json:"releases"`
}

// ReleasesResponse lists one plugin's releases for an administrator.
type ReleasesResponse struct {
	Releases []coreplugin.Release `json:"releases"`
}

// CreatePluginRequest reserves a catalog name.
type CreatePluginRequest struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
}

// PluginStateRequest sets a catalog entry's stored `archived` flag.
type PluginStateRequest struct {
	Archived bool `json:"archived"`
}

// ReleaseStateRequest sets a release's stored state. Only withdrawal exists
// today, so Yanked must be true; the reason is optional.
type ReleaseStateRequest struct {
	Yanked bool   `json:"yanked"`
	Reason string `json:"reason,omitempty"`
}

// Space activation paths. An activation belongs to a space, so these are
// space-scoped where the catalog routes above are deployment-scoped.
const (
	// SpaceActivationsPath lists a space's activations and creates one.
	SpaceActivationsPath = "/api/spaces/%s/plugin-activations"
	// SpaceActivationPath changes one activation: its pin, or whether it is
	// suspended.
	SpaceActivationPath = "/api/spaces/%s/plugin-activations/%s"
	// SpacePluginCurationPath sets who fills the space's activation list.
	SpacePluginCurationPath = "/api/spaces/%s/plugin-curation"
	// SpacePluginAcquisitionPath sets whether the space's runs may add a plugin
	// to their own Task.
	SpacePluginAcquisitionPath = "/api/spaces/%s/plugin-acquisition"
)

// ActivationsResponse is what a space has activated and who fills the list.
//
// The curation mode travels with the activations because reading one without
// the other misleads: an empty list means "nothing activated yet" in open mode
// and "nothing may be named" in curated mode.
type ActivationsResponse struct {
	Curation    coreplugin.Curation     `json:"curation"`
	Acquisition coreplugin.Acquisition  `json:"acquisition"`
	Activations []coreplugin.Activation `json:"activations"`
}

// ActivateRequest pins a release for a space. An empty Version takes the newest
// release the space could be pinned to.
type ActivateRequest struct {
	PluginName string `json:"plugin_name"`
	Version    string `json:"version,omitempty"`
}

// UpdateActivationRequest changes one activation. Both fields are optional and
// they are separate decisions: moving a pin is not suspending, and a request
// naming neither changes nothing.
type UpdateActivationRequest struct {
	Version *string `json:"version,omitempty"`
	Enabled *bool   `json:"enabled,omitempty"`
}

// SetCurationRequest chooses who fills the space's activation list.
type SetCurationRequest struct {
	Curation coreplugin.Curation `json:"curation"`
}

// SetAcquisitionRequest chooses whether the space's runs may add a plugin to
// their own Task.
type SetAcquisitionRequest struct {
	Acquisition coreplugin.Acquisition `json:"acquisition"`
}

// Available-plugin paths: a space's activation ceiling, read-only. A member
// reads it on the space route; a run reads its own space's on the worker route,
// through the run bridge. See docs/design/plugin-space-distribution.md §16.
const (
	// SpaceAvailablePath searches what the space's runs may use; the query
	// goes in QuerySearch.
	SpaceAvailablePath = "/api/spaces/%s/available-plugins"
	// SpaceAvailablePluginPath is one plugin of it, with its capability report.
	SpaceAvailablePluginPath = "/api/spaces/%s/available-plugins/%s"
	// WorkerAvailablePath and WorkerAvailablePluginPath are the same reads for
	// the space of the run the path names.
	WorkerAvailablePath       = "/api/worker/task-runs/%s/available-plugins"
	WorkerAvailablePluginPath = "/api/worker/task-runs/%s/available-plugins/%s"
	// WorkerTaskPluginsPath adds a plugin from that ceiling to the run's Task.
	WorkerTaskPluginsPath = "/api/worker/task-runs/%s/task-plugins"
	// WorkerTaskPluginUploadsPath adds a package the run uploads, the archive
	// as the body, to the run's Task.
	WorkerTaskPluginUploadsPath = "/api/worker/task-runs/%s/task-plugin-uploads"
)

// QueryHandoff asks an upload to hand off to a successor run, as
// AddTaskPluginRequest.Handoff does for a catalog addition.
const QueryHandoff = "handoff"

// AddTaskPluginRequest names the plugin a run adds to its Task, and whether
// the run hands off to a successor that loads it as soon as it ends.
type AddTaskPluginRequest struct {
	PluginName string `json:"plugin_name"`
	Handoff    bool   `json:"handoff,omitempty"`
}

// AddTaskPluginResponse is what adding did: staged, already_staged, or
// already_loaded, the release the Task gets, and whether the add activated the
// plugin in an open space and whether the run will hand off.
type AddTaskPluginResponse struct {
	Outcome   string `json:"outcome"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Digest    string `json:"digest"`
	Activated bool   `json:"activated"`
	Handoff   bool   `json:"handoff"`
}

// QuerySearch carries the search terms of an available-plugin search.
const QuerySearch = "q"

// AvailablePlugin is one plugin a space's runs may use and the exact release
// they would get, with what that release contributes.
//
// It carries the catalog-safe capability report and nothing a run has no use
// for — not the object key or the publisher — because a run reads it too.
type AvailablePlugin struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version"`
	Digest      string `json:"digest"`
	// Activated is false only in an open space, for a plugin no agent has
	// named yet: naming it activates this release.
	Activated  bool                  `json:"activated"`
	Inspection coreplugin.Inspection `json:"inspection"`
}

// NewAvailablePlugin is the one conversion both routes use.
func NewAvailablePlugin(p coreplugin.Plugin, r coreplugin.Release, activated bool) AvailablePlugin {
	return AvailablePlugin{
		Name:        p.Name,
		DisplayName: p.DisplayName,
		Description: p.Description,
		Version:     r.Version,
		Digest:      r.Digest,
		Activated:   activated,
		Inspection:  r.Inspection,
	}
}

// AvailablePluginsResponse is one bounded page of a search.
type AvailablePluginsResponse struct {
	Curation coreplugin.Curation `json:"curation"`
	Plugins  []AvailablePlugin   `json:"plugins"`
	// Matches counts every match, of which Plugins holds the first few;
	// Available counts the whole ceiling, so a miss can say whether the query
	// or the space came up empty.
	Matches   int `json:"matches"`
	Available int `json:"available"`
}
