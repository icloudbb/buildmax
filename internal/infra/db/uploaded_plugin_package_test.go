package db

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// One digest is one record: a second upload of the same bytes reads back the
// first record rather than storing another or failing.
func TestUploadedPluginPackageIsRecordedOncePerDigest(t *testing.T) {
	s, ctx := newTestStore(t)
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	digest := "sha256:" + hex.EncodeToString(raw)

	if _, err := s.GetUploadedPluginPackage(ctx, digest); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("missing record err = %v, want ErrNotFound", err)
	}
	first, err := s.PutUploadedPluginPackage(ctx, coreplugin.UploadedPackage{
		Digest: digest, PluginName: "my-tools", Version: "0.1.0", ObjectKey: "bm/uploaded/plugins/my-tools/x.tar.gz",
		SizeBytes: 42, Inspection: coreplugin.Inspection{Skills: []string{"build"}},
	})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if first.PluginName != "my-tools" || first.SizeBytes != 42 || len(first.Inspection.Skills) != 1 || first.CreatedAt.IsZero() {
		t.Fatalf("record = %+v", first)
	}
	again, err := s.PutUploadedPluginPackage(ctx, coreplugin.UploadedPackage{
		Digest: digest, PluginName: "my-tools", Version: "0.1.0", ObjectKey: "elsewhere",
	})
	if err != nil {
		t.Fatalf("second Put: %v", err)
	}
	if again.ObjectKey != first.ObjectKey || !again.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("second Put = %+v, want the first record %+v", again, first)
	}
}

// An uploaded entry keeps its marker through staging and the committed
// revision, so a later run knows to recheck the space's upload policy.
func TestAnUploadedEntryKeepsItsMarkerThroughStaging(t *testing.T) {
	s, _, _, runID := seedTaskForCheckpoint(t)
	ctx := t.Context()
	runningRun(t, s, runID)
	entry := coreplugin.EnvironmentEntry{
		PluginName: "my-tools", Version: "0.1.0", Digest: "sha256:" + hex.EncodeToString(make([]byte, 32)),
		Installer: coreplugin.EntryInstallerAutonomous, Scope: coreplugin.EntryScopeTask,
		AddedInTaskRunID: runID, Uploaded: true,
	}
	staged, added, err := s.StageTaskRunPluginEntry(ctx, runID, entry, false)
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	if !added || !staged.Uploaded {
		t.Fatalf("staged = %+v, added = %v", staged, added)
	}
	run := reread(t, s, runID)
	if len(run.PluginEnvironmentPending) != 1 || !run.PluginEnvironmentPending[0].Uploaded {
		t.Fatalf("pending = %+v, want the uploaded marker kept", run.PluginEnvironmentPending)
	}
}
