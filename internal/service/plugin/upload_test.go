package plugin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"testing/fstest"

	coreaudit "github.com/icloudbb/buildmax/internal/core/audit"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/mock"
)

func newUploadService(t *testing.T, acquisition coreplugin.Acquisition) (*Service, *mock.MockPluginStore, *mock.MockPluginEnvironmentStore, *mock.MockUploadedPluginPackageStore, *fakeAudit) {
	t.Helper()
	s, catalog, envs, events := newAcquisitionService(t, coreplugin.CurationCurated, acquisition)
	uploads := mock.NewMockUploadedPluginPackageStore()
	s.Uploads = uploads
	return s, catalog, envs, uploads, events
}

func ownPackage(t *testing.T, name string, extra fstest.MapFS) []byte {
	t.Helper()
	src := fstest.MapFS{"skills/build/SKILL.md": file("# build\n")}
	for k, v := range extra {
		src[k] = v
	}
	return validPackage(t, "name: "+name+"\nversion: 0.1.0\n", src)
}

func uploadInput(data []byte, loaded ...coreplugin.Pin) AddUploadInput {
	return AddUploadInput{SpaceID: testSpace, TaskRunID: testRun, Body: bytes.NewReader(data), PrincipalID: testPrincipal, Loaded: loaded}
}

func TestAddUploadToTaskStoresOncePerDigestAndStages(t *testing.T) {
	s, _, envs, uploads, events := newUploadService(t, coreplugin.AcquisitionAny)
	packages := s.Packages.(*mock.MockPluginPackageStorage)
	ctx := context.Background()
	data := ownPackage(t, "my-tools", nil)

	got, err := s.AddUploadToTask(ctx, uploadInput(data))
	if err != nil {
		t.Fatalf("AddUploadToTask: %v", err)
	}
	if got.Outcome != AddStaged || got.Entry.PluginName != "my-tools" || got.Entry.Version != "0.1.0" || !got.Entry.Uploaded {
		t.Fatalf("result = %+v", got)
	}
	staged := envs.Staged[testRun]
	if len(staged) != 1 || !staged[0].Uploaded || staged[0].Scope != coreplugin.EntryScopeTask ||
		staged[0].AddedBy != testPrincipal || staged[0].AddedInTaskRunID != testRun {
		t.Fatalf("staged = %+v", staged)
	}
	stored, err := uploads.GetUploadedPluginPackage(ctx, got.Entry.Digest)
	if err != nil {
		t.Fatalf("the package record is missing: %v", err)
	}
	if !bytes.Equal(packages.Objects[stored.ObjectKey], data) {
		t.Fatalf("stored bytes under %q differ from the upload", stored.ObjectKey)
	}
	if !events.has(coreaudit.PluginTaskAdded) {
		t.Fatalf("no %s event in %v", coreaudit.PluginTaskAdded, events.actions())
	}

	// Another run uploading the same bytes reuses the record and the object.
	other := uploadInput(data)
	other.TaskRunID = "run_2"
	if _, err := s.AddUploadToTask(ctx, other); err != nil {
		t.Fatalf("second upload: %v", err)
	}
	if uploads.Puts != 1 || len(packages.Objects) != 1 {
		t.Fatalf("records = %d, objects = %d; want one of each", uploads.Puts, len(packages.Objects))
	}

	// The same run uploading it again changes nothing.
	again, err := s.AddUploadToTask(ctx, uploadInput(data))
	if err != nil || again.Outcome != AddAlreadyStaged {
		t.Fatalf("repeat = %+v, %v; want already_staged", again, err)
	}
}

func TestAddUploadToTaskRefusals(t *testing.T) {
	mcp := fstest.MapFS{"mcp.json": file(`{"mcpServers":{"x":{"type":"stdio","command":"x"}}}`)}
	tests := []struct {
		name        string
		acquisition coreplugin.Acquisition
		data        func(t *testing.T) []byte
		loaded      []coreplugin.Pin
		want        error
	}{
		{"acquisition off", coreplugin.AcquisitionOff, func(t *testing.T) []byte { return ownPackage(t, "mine", nil) }, nil, ErrAcquisitionOff},
		{"catalog only", coreplugin.AcquisitionCatalog, func(t *testing.T) []byte { return ownPackage(t, "mine", nil) }, nil, ErrUploadsNotAllowed},
		{"not an archive", coreplugin.AcquisitionAny, func(*testing.T) []byte { return []byte("not a tarball") }, nil, ErrInvalidPackage},
		{"no version", coreplugin.AcquisitionAny, func(t *testing.T) []byte { return validPackage(t, "name: mine\n", nil) }, nil, ErrInvalidPackage},
		{"executable content", coreplugin.AcquisitionAny, func(t *testing.T) []byte { return ownPackage(t, "mine", mcp) }, nil, ErrExecutableContent},
		{"a catalog name", coreplugin.AcquisitionAny, func(t *testing.T) []byte { return ownPackage(t, "docs", nil) }, nil, ErrUploadNameTaken},
		{
			"a loaded plugin's name with other contents", coreplugin.AcquisitionAny,
			func(t *testing.T) []byte { return ownPackage(t, "mine", nil) },
			[]coreplugin.Pin{{PluginName: "mine", Version: "0.0.1", Digest: "sha256:" + string(bytes.Repeat([]byte("a"), 64))}},
			ErrUploadNameTaken,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, catalog, envs, uploads, _ := newUploadService(t, tc.acquisition)
			publishInto(t, catalog, "docs", "1.0.0", skillOnly())
			_, err := s.AddUploadToTask(context.Background(), uploadInput(tc.data(t), tc.loaded...))
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(envs.Staged[testRun]) != 0 || len(uploads.Packages) != 0 ||
				len(s.Packages.(*mock.MockPluginPackageStorage).Objects) != 0 {
				t.Fatal("a refused upload stored or staged something")
			}
		})
	}
}

func TestTaskAdditionPinsLoadAnUploadOnlyWhileTheSpaceAllowsUploads(t *testing.T) {
	s, _, envs, _, _ := newUploadService(t, coreplugin.AcquisitionAny)
	ctx := context.Background()
	got, err := s.AddUploadToTask(ctx, uploadInput(ownPackage(t, "my-tools", nil)))
	if err != nil {
		t.Fatalf("AddUploadToTask: %v", err)
	}
	envs.Environments["env_1"] = &coreplugin.PluginEnvironment{ID: "env_1", Entries: envs.Staged[testRun]}
	base := "env_1"

	pins, err := s.TaskAdditionPins(ctx, testSpace, &base, nil)
	if err != nil {
		t.Fatalf("TaskAdditionPins: %v", err)
	}
	if len(pins) != 1 || pins[0] != got.Entry.Pin() {
		t.Fatalf("pins = %+v, want the uploaded package at its digest", pins)
	}

	// Narrowing the policy is the revocation: a later run fails rather than
	// loading an unreviewed package the space no longer allows.
	for _, narrower := range []coreplugin.Acquisition{coreplugin.AcquisitionCatalog, coreplugin.AcquisitionOff} {
		if err := s.Spaces.SetSpacePluginAcquisition(ctx, testSpace, narrower); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TaskAdditionPins(ctx, testSpace, &base, nil); !errors.Is(err, ErrAdditionUnavailable) {
			t.Fatalf("under %s err = %v, want ErrAdditionUnavailable", narrower, err)
		}
	}
}

func TestOpenPinnedPackageServesTheBytesThePinsDigestNames(t *testing.T) {
	s, _, _, _, _ := newUploadService(t, coreplugin.AcquisitionAny)
	ctx := context.Background()
	data := ownPackage(t, "my-tools", nil)
	got, err := s.AddUploadToTask(ctx, uploadInput(data))
	if err != nil {
		t.Fatalf("AddUploadToTask: %v", err)
	}
	body, _, err := s.OpenPinnedPackage(ctx, got.Entry.Pin())
	if err != nil {
		t.Fatalf("OpenPinnedPackage: %v", err)
	}
	served, _ := io.ReadAll(body)
	_ = body.Close()
	if !bytes.Equal(served, data) {
		t.Fatal("served bytes differ from the upload")
	}
	wrongName := got.Entry.Pin()
	wrongName.PluginName = "someone-else"
	if _, _, err := s.OpenPinnedPackage(ctx, wrongName); err == nil {
		t.Fatal("a pin naming another plugin was served the upload")
	}
}
