package space

import (
	"encoding/json"
	"net/http"
	"testing"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
)

func TestAvailablePluginRoutesReadTheCeilingAndChangeNothing(t *testing.T) {
	f := newActivationFixture(t, coreplugin.CurationOpen)
	f.publish(t, "pdf-tools", "1.0.0", coreplugin.Inspection{Skills: []string{"extract-tables"}})
	f.publish(t, "hooked", "1.0.0", coreplugin.Inspection{Hooks: []coreplugin.Hook{{Event: "pre_tool_use"}}})

	rec := f.call(t, http.MethodGet, "u_member", "/available-plugins?q=tables", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}
	var page pluginwire.AvailablePluginsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if page.Curation != coreplugin.CurationOpen || page.Matches != 1 || page.Available != 1 ||
		len(page.Plugins) != 1 || page.Plugins[0].Name != "pdf-tools" || page.Plugins[0].Activated {
		t.Fatalf("search = %+v", page)
	}

	rec = f.call(t, http.MethodGet, "u_member", "/available-plugins/pdf-tools", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("inspect: %d %s", rec.Code, rec.Body)
	}
	var one pluginwire.AvailablePlugin
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if one.Version != "1.0.0" || len(one.Inspection.Skills) != 1 || one.Inspection.Skills[0] != "extract-tables" {
		t.Fatalf("inspect = %+v", one)
	}
	// Neither read activated anything, even in an open space.
	rec = f.call(t, http.MethodGet, "u_member", "/plugin-activations", "")
	var activations pluginwire.ActivationsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &activations); err != nil || len(activations.Activations) != 0 {
		t.Fatalf("activations after reads = %+v, %v", activations, err)
	}

	for path, want := range map[string]int{
		"/available-plugins/hooked":  http.StatusUnprocessableEntity,
		"/available-plugins/missing": http.StatusNotFound,
	} {
		if rec := f.call(t, http.MethodGet, "u_member", path, ""); rec.Code != want {
			t.Fatalf("%s: %d, want %d (%s)", path, rec.Code, want, rec.Body)
		}
	}
	for _, path := range []string{"/available-plugins", "/available-plugins/pdf-tools"} {
		if rec := f.call(t, http.MethodGet, "u_outsider", path, ""); rec.Code == http.StatusOK {
			t.Fatalf("%s: a non-member read the ceiling", path)
		}
	}
}

func TestAvailablePluginRoutesInACuratedSpaceShowOnlyActivations(t *testing.T) {
	f := newActivationFixture(t, coreplugin.CurationCurated)
	f.publish(t, "code-review", "1.0.0", coreplugin.Inspection{Skills: []string{"review"}})
	f.publish(t, "docs", "1.0.0", coreplugin.Inspection{Skills: []string{"write"}})
	if rec := f.call(t, http.MethodPost, "u_owner", "/plugin-activations", `{"plugin_name":"code-review"}`); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("activate: %d %s", rec.Code, rec.Body)
	}

	rec := f.call(t, http.MethodGet, "u_member", "/available-plugins", "")
	var page pluginwire.AvailablePluginsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if page.Available != 1 || len(page.Plugins) != 1 || page.Plugins[0].Name != "code-review" || !page.Plugins[0].Activated {
		t.Fatalf("curated ceiling = %+v", page)
	}
	if rec := f.call(t, http.MethodGet, "u_member", "/available-plugins/docs", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inspect unactivated: %d %s", rec.Code, rec.Body)
	}
}
