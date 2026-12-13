package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreaudit "github.com/icloudbb/buildmax/internal/core/audit"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// A run may also add a package of its own to its Task — one from a private
// source or one the Agent built — when its space's acquisition policy is
// `any`. Such a package passes the same archive checks and executable-content
// gate as a published release, is stored once under its digest, and is loaded
// by a later run only while the space still allows uploads. See
// docs/design/plugin-space-distribution.md §16.

// ErrUploadsNotAllowed means the space lets its runs add catalog plugins but
// not packages they upload.
var ErrUploadsNotAllowed = errors.New("this space lets a running agent add plugins from its catalog only, not packages it uploads; a space admin can allow uploaded packages in the space's plugin settings")

// ErrUploadNameTaken means an uploaded package uses a name that already means
// something else to this run: a catalog plugin, or a plugin the run loads or
// staged with other contents.
var ErrUploadNameTaken = errors.New("the package's plugin name is already taken")

// uploadedKeyPrefix keeps uploaded packages apart from the catalog's in the
// object store: they belong to the Tasks that reference them, not to the
// deployment's catalog.
const uploadedKeyPrefix = "uploaded"

// AddUploadInput is one run adding a package it uploaded to its Task.
type AddUploadInput struct {
	SpaceID      string
	TaskRunID    string
	Body         io.Reader
	PrincipalID  string
	Loaded       []coreplugin.Pin
	Handoff      bool
	WorkflowStep bool
}

// AddUploadToTask checks an uploaded package, stores it once per digest, and
// stages it for the run's Task. The policy is checked before the bytes are
// read, and nothing is stored or staged for a package that fails a check.
func (s *Service) AddUploadToTask(ctx context.Context, in AddUploadInput) (*AddToTaskResult, error) {
	if s.Environments == nil || s.Spaces == nil || s.Uploads == nil || s.Packages == nil {
		return nil, errors.New("uploaded plugin packages are not configured")
	}
	space, err := s.Spaces.GetSpace(ctx, in.SpaceID)
	if err != nil {
		return nil, err
	}
	if space == nil {
		return nil, apierr.ErrNotFound
	}
	policy := coreplugin.NormalizeAcquisition(string(space.PluginAcquisition))
	if !policy.AllowsCatalog() {
		return nil, ErrAcquisitionOff
	}
	if !policy.AllowsUploads() {
		return nil, ErrUploadsNotAllowed
	}
	if in.Handoff && in.WorkflowStep {
		return nil, ErrHandoffInWorkflowStep
	}

	staged, pkg, err := s.checkedPackage(in.Body)
	if err != nil {
		return nil, err
	}
	defer staged.cleanup()
	name, version := pkg.Manifest.Name, pkg.Manifest.Version
	inspection := toInspection(pkg)
	if len(inspection.Hooks) > 0 || len(inspection.MCP) > 0 {
		return nil, fmt.Errorf("%w: %s@%s", ErrExecutableContent, name, version)
	}
	for _, pin := range in.Loaded {
		if pin.PluginName != name {
			continue
		}
		if pin.Digest == staged.digest {
			return &AddToTaskResult{Outcome: AddAlreadyLoaded, Entry: coreplugin.EnvironmentEntry{
				PluginName: name, Version: pin.Version, Digest: pin.Digest, Uploaded: true,
			}}, nil
		}
		return nil, fmt.Errorf("%w: this run already loads a plugin named %q; give the package another name in its manifest", ErrUploadNameTaken, name)
	}
	catalogEntry, err := s.Catalog.GetPlugin(ctx, name)
	if err != nil {
		return nil, err
	}
	if catalogEntry != nil {
		return nil, fmt.Errorf("%w: the catalog already has a plugin named %q, so an uploaded package cannot use it; give the package another name in its manifest", ErrUploadNameTaken, name)
	}

	stored, err := s.storeUpload(ctx, staged, coreplugin.UploadedPackage{
		Digest:     staged.digest,
		PluginName: name,
		Version:    version,
		SizeBytes:  staged.size,
		Inspection: inspection,
	})
	if err != nil {
		return nil, err
	}
	entry := coreplugin.EnvironmentEntry{
		PluginName:       stored.PluginName,
		Version:          stored.Version,
		Digest:           stored.Digest,
		Installer:        coreplugin.EntryInstallerAutonomous,
		Scope:            coreplugin.EntryScopeTask,
		AddedBy:          in.PrincipalID,
		AddedInTaskRunID: in.TaskRunID,
		Uploaded:         true,
	}
	got, added, err := s.Environments.StageTaskRunPluginEntry(ctx, in.TaskRunID, entry, in.Handoff)
	if err != nil {
		return nil, err
	}
	if !added {
		if got.Digest != entry.Digest {
			return nil, fmt.Errorf("%w: this run already added a plugin named %q with other contents; give the package another name in its manifest", ErrUploadNameTaken, name)
		}
		return &AddToTaskResult{Outcome: AddAlreadyStaged, Entry: *got, Handoff: in.Handoff}, nil
	}
	s.Audit.Record(ctx, coreaudit.Event{
		SpaceID:    in.SpaceID,
		ActorType:  coreaudit.ActorUser,
		ActorID:    in.PrincipalID,
		TaskRunID:  in.TaskRunID,
		Action:     coreaudit.PluginTaskAdded,
		TargetType: "plugin",
		TargetID:   releaseTarget(entry.PluginName, entry.Version),
		Detail:     releaseDetail(entry.PluginName, entry.Version, entry.Digest) + " uploaded",
	})
	return &AddToTaskResult{Outcome: AddStaged, Entry: *got, Handoff: in.Handoff}, nil
}

// storeUpload stores the bytes once, then the record. Bytes go first for the
// reason Publish gives: a failure between the two leaves an orphan at a
// content-addressed key rather than a record pointing at nothing.
func (s *Service) storeUpload(ctx context.Context, staged stagedPackage, pkg coreplugin.UploadedPackage) (*coreplugin.UploadedPackage, error) {
	existing, err := s.Uploads.GetUploadedPluginPackage(ctx, pkg.Digest)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, apierr.ErrNotFound) {
		return nil, err
	}
	key, err := s.Packages.PackageKey(path.Join(s.KeyPrefix, uploadedKeyPrefix), pkg.PluginName, pkg.Digest)
	if err != nil {
		return nil, err
	}
	if err := s.storeBytes(ctx, key, staged.path); err != nil {
		return nil, err
	}
	pkg.ObjectKey = key
	return s.Uploads.PutUploadedPluginPackage(ctx, pkg)
}

// checkUploadedAddition decides whether a later run may load an uploaded
// package its Task added: the space must still allow uploads, the record must
// still exist, and the package must still pass the executable-content gate.
func (s *Service) checkUploadedAddition(ctx context.Context, spaceID string, entry coreplugin.EnvironmentEntry) error {
	if s.Spaces == nil || s.Uploads == nil {
		return fmt.Errorf("%w: %s (this deployment cannot load uploaded packages)", ErrAdditionUnavailable, entry.PluginName)
	}
	space, err := s.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return err
	}
	if space == nil || !coreplugin.NormalizeAcquisition(string(space.PluginAcquisition)).AllowsUploads() {
		return fmt.Errorf("%w: %s is a package an earlier run uploaded, and this space no longer allows uploaded packages", ErrAdditionUnavailable, entry.PluginName)
	}
	pkg, err := s.Uploads.GetUploadedPluginPackage(ctx, entry.Digest)
	if errors.Is(err, apierr.ErrNotFound) {
		return fmt.Errorf("%w: the uploaded package %s@%s is no longer stored", ErrAdditionUnavailable, entry.PluginName, entry.Version)
	}
	if err != nil {
		return err
	}
	if len(pkg.Inspection.Hooks) > 0 || len(pkg.Inspection.MCP) > 0 {
		return fmt.Errorf("%w: %s (%v)", ErrAdditionUnavailable, entry.PluginName, ErrExecutableContent)
	}
	return nil
}

// OpenPinnedPackage streams the bytes a run's pin names: the catalog release
// at that name and version when its digest matches, otherwise the uploaded
// package with that digest. The digest decides, so an uploaded package can
// never be served in place of a release or the other way round.
func (s *Service) OpenPinnedPackage(ctx context.Context, pin coreplugin.Pin) (io.ReadCloser, int64, error) {
	release, err := s.Catalog.GetPluginRelease(ctx, pin.PluginName, pin.Version)
	if err != nil {
		return nil, 0, err
	}
	if release != nil && release.Digest == pin.Digest {
		return s.Packages.Open(ctx, release.ObjectKey)
	}
	if s.Uploads == nil {
		return nil, 0, apierr.ErrNotFound
	}
	pkg, err := s.Uploads.GetUploadedPluginPackage(ctx, pin.Digest)
	if err != nil {
		return nil, 0, err
	}
	if pkg.PluginName != pin.PluginName {
		return nil, 0, apierr.ErrNotFound
	}
	return s.Packages.Open(ctx, pkg.ObjectKey)
}
