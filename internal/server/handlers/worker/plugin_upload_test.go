package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	archive "github.com/icloudbb/buildmax/internal/infra/pluginarchive"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/mock"
)

func packedPlugin(t *testing.T, manifest string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := archive.Pack(&buf, fstest.MapFS{
		"plugin.yaml":           {Data: []byte(manifest)},
		"skills/build/SKILL.md": {Data: []byte("# build\n")},
	}, archive.Limits{}); err != nil {
		t.Fatalf("Pack: %v", err)
	}
	return buf.Bytes()
}

func (f *pinFixture) upload(t *testing.T, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/worker/task-runs/"+pluginTestRun+"/task-plugin-uploads", bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+runTokenFor(t, pluginTestRun, "tk_1"))
	req.Header.Set("Content-Type", "application/gzip")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

// An uploaded package goes through the same route checks as a catalog
// addition, and a run pinned to it downloads it by its digest.
func TestARunUploadsAPackageForItsTaskAndALaterRunDownloadsIt(t *testing.T) {
	f := newPinFixture(t, nil)
	ctx := context.Background()
	envs := mock.NewMockPluginEnvironmentStore()
	f.svc.Environments = envs
	f.svc.Uploads = mock.NewMockUploadedPluginPackageStore()
	if _, err := f.catalog.CreatePlugin(ctx, coreplugin.CreateInput{Name: "code-review", CreatedBy: "u_1"}); err != nil {
		t.Fatalf("CreatePlugin: %v", err)
	}
	data := packedPlugin(t, "name: my-tools\nversion: 0.1.0\n")

	if err := f.svc.Spaces.SetSpacePluginAcquisition(ctx, pluginTestSpace, coreplugin.AcquisitionCatalog); err != nil {
		t.Fatal(err)
	}
	if rec := f.upload(t, data); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "uploaded packages") {
		t.Fatalf("catalog-only space = %d %s, want 403 naming uploaded packages", rec.Code, rec.Body.String())
	}
	if err := f.svc.Spaces.SetSpacePluginAcquisition(ctx, pluginTestSpace, coreplugin.AcquisitionAny); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		body []byte
		want int
	}{
		"not an archive": {[]byte("nope"), http.StatusUnprocessableEntity},
		"a catalog name": {packedPlugin(t, "name: code-review\nversion: 0.1.0\n"), http.StatusConflict},
	} {
		if rec := f.upload(t, tc.body); rec.Code != tc.want {
			t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body.String(), tc.want)
		}
	}
	if len(envs.Staged) != 0 {
		t.Fatalf("a refused upload staged %v", envs.Staged)
	}

	rec := f.upload(t, data)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body.String())
	}
	var got pluginwire.AddTaskPluginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Outcome != "staged" || got.Name != "my-tools" || got.Version != "0.1.0" {
		t.Fatalf("response = %+v", got)
	}

	// A later run is pinned to the staged entry; its digest picks the bytes.
	f.runs.Runs[0].PluginPins = []coreplugin.Pin{envs.Staged[pluginTestRun][0].Pin()}
	dl := f.download(t, "my-tools", "0.1.0")
	if dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), data) {
		t.Fatalf("download = %d, %d bytes; want the uploaded package", dl.Code, dl.Body.Len())
	}
	if dl.Header().Get(pluginwire.DigestHeader) != got.Digest {
		t.Errorf("digest header = %q, want %q", dl.Header().Get(pluginwire.DigestHeader), got.Digest)
	}
}
