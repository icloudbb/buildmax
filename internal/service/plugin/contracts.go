package plugin

import (
	"context"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// CatalogStore is the persistence capability used by Marketplace catalog
// orchestration. The service owns this port because it owns the transaction
// sequence and selection rules that consume it.
type CatalogStore interface {
	CreatePlugin(ctx context.Context, in coreplugin.CreateInput) (*coreplugin.Plugin, error)
	GetPlugin(ctx context.Context, name string) (*coreplugin.Plugin, error)
	ListPlugins(ctx context.Context, includeArchived bool) ([]coreplugin.Plugin, error)
	UpdatePlugin(ctx context.Context, name string, in coreplugin.UpdateInput) (*coreplugin.Plugin, error)
	SetPluginArchived(ctx context.Context, name string, archived bool) error
	CreatePluginRelease(ctx context.Context, in coreplugin.CreateReleaseInput) (*coreplugin.Release, error)
	GetPluginRelease(ctx context.Context, name, version string) (*coreplugin.Release, error)
	ListPluginReleases(ctx context.Context, name string) ([]coreplugin.Release, error)
	YankPluginRelease(ctx context.Context, name, version, actor, reason string) error
}

// ActivationStore is the persistence capability used to curate and resolve
// the plugin releases available to a space.
type ActivationStore interface {
	ActivatePlugin(ctx context.Context, in coreplugin.ActivateInput) (*coreplugin.Activation, error)
	GetPluginActivation(ctx context.Context, spaceID, pluginName string) (*coreplugin.Activation, error)
	ListPluginActivations(ctx context.Context, spaceID string) ([]coreplugin.Activation, error)
	MovePluginActivationPin(ctx context.Context, in coreplugin.MovePinInput) (*coreplugin.Activation, error)
	SetPluginActivationEnabled(ctx context.Context, spaceID, pluginName string, enabled bool, actorID string) (*coreplugin.Activation, error)
}

// EnvironmentStore is the persistence capability behind Task-scoped
// acquisition: what a run stages for its Task, and the revisions a later run
// is based on. Committing a revision is not here — it happens in the
// transaction that advances the Task's workspace head.
type EnvironmentStore interface {
	StageTaskRunPluginEntry(ctx context.Context, taskRunID string, entry coreplugin.EnvironmentEntry, handoff bool) (*coreplugin.EnvironmentEntry, bool, error)
	GetPluginEnvironment(ctx context.Context, publicID string) (*coreplugin.PluginEnvironment, error)
}

// UploadStore records the packages runs uploaded for their Tasks, one record
// per digest.
type UploadStore interface {
	// PutUploadedPluginPackage records pkg unless its digest is already
	// recorded, and returns the record the digest names either way.
	PutUploadedPluginPackage(ctx context.Context, pkg coreplugin.UploadedPackage) (*coreplugin.UploadedPackage, error)
	// GetUploadedPluginPackage returns the record for digest, or
	// apierr.ErrNotFound.
	GetUploadedPluginPackage(ctx context.Context, digest string) (*coreplugin.UploadedPackage, error)
}
