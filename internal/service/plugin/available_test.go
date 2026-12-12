package plugin

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

func availableNames(t *testing.T, got []AvailablePlugin) []string {
	t.Helper()
	names := make([]string, 0, len(got))
	for _, p := range got {
		names = append(names, fmt.Sprintf("%s@%s activated=%t", p.Plugin.Name, p.Release.Version, p.Activated))
	}
	return names
}

func assertNames(t *testing.T, got []AvailablePlugin, want ...string) {
	t.Helper()
	names := availableNames(t, got)
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("available = %v, want %v", names, want)
	}
}

func TestAvailableInACuratedSpaceIsTheEnabledActivationsAtTheirPins(t *testing.T) {
	s, catalog, _, _ := newActivationService(t, coreplugin.CurationCurated)
	ctx := context.Background()
	publishInto(t, catalog, "code-review", "1.0.0", skillOnly())
	publishInto(t, catalog, "docs", "2.0.0", skillOnly())
	publishInto(t, catalog, "paused", "1.0.0", skillOnly())
	publishInto(t, catalog, "unactivated", "1.0.0", skillOnly())
	for _, name := range []string{"code-review", "docs", "paused"} {
		if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: name, ActorID: testAdmin}); err != nil {
			t.Fatalf("Activate %s: %v", name, err)
		}
	}
	// A newer release changes nothing until a person moves the pin.
	publishInto(t, catalog, "code-review", "1.1.0", skillOnly())
	if _, err := s.SetActivationEnabled(ctx, testSpace, "paused", false, testAdmin); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	got, err := s.Available(ctx, testSpace)
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	if got.Curation != coreplugin.CurationCurated {
		t.Fatalf("curation = %q", got.Curation)
	}
	assertNames(t, got.Plugins, "code-review@1.0.0 activated=true", "docs@2.0.0 activated=true")
}

func TestAvailableInAnOpenSpaceAddsWhatNamingWouldActivate(t *testing.T) {
	s, catalog, _, _ := newActivationService(t, coreplugin.CurationOpen)
	ctx := context.Background()
	publishInto(t, catalog, "code-review", "1.0.0", skillOnly())
	if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: "code-review", ActorID: testAdmin}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	publishInto(t, catalog, "code-review", "1.1.0", skillOnly())
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())
	publishInto(t, catalog, "docs", "2.0.0", skillOnly())
	publishInto(t, catalog, "docs", "3.0.0-rc.1", skillOnly())
	publishInto(t, catalog, "hooked", "1.0.0", withHook())
	publishInto(t, catalog, "retired", "1.0.0", skillOnly())
	if err := catalog.SetPluginArchived(ctx, "retired", true); err != nil {
		t.Fatalf("archive: %v", err)
	}
	publishInto(t, catalog, "withdrawn", "1.0.0", skillOnly())
	if err := catalog.YankPluginRelease(ctx, "withdrawn", "1.0.0", testAdmin, "broken"); err != nil {
		t.Fatalf("yank: %v", err)
	}
	publishInto(t, catalog, "paused", "1.0.0", skillOnly())
	if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: "paused", ActorID: testAdmin}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if _, err := s.SetActivationEnabled(ctx, testSpace, "paused", false, testAdmin); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	got, err := s.Available(ctx, testSpace)
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	// The activated plugin keeps its pin; docs is offered at the release naming
	// it would pin (no prerelease); executable, archived, withdrawn, and
	// suspended plugins are outside the ceiling.
	assertNames(t, got.Plugins, "code-review@1.0.0 activated=true", "docs@2.0.0 activated=false")
}

func TestAvailableNamedSaysWhyAPluginIsOutside(t *testing.T) {
	curated, cCatalog, _, _ := newActivationService(t, coreplugin.CurationCurated)
	open, oCatalog, _, _ := newActivationService(t, coreplugin.CurationOpen)
	ctx := context.Background()
	publishInto(t, cCatalog, "docs", "1.0.0", skillOnly())
	publishInto(t, oCatalog, "docs", "1.0.0", skillOnly())
	publishInto(t, oCatalog, "hooked", "1.0.0", withHook())
	publishInto(t, oCatalog, "paused", "1.0.0", skillOnly())
	if _, err := open.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: "paused", ActorID: testAdmin}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if _, err := open.SetActivationEnabled(ctx, testSpace, "paused", false, testAdmin); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	cases := []struct {
		name   string
		s      *Service
		plugin string
		want   error
	}{
		{"curated, not activated", curated, "docs", ErrNotActivated},
		{"not in the catalog", open, "nope", apierr.ErrNotFound},
		{"executable content", open, "hooked", ErrExecutableContent},
		{"suspended", open, "paused", ErrActivationSuspended},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.s.AvailableNamed(ctx, testSpace, tc.plugin); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}

	got, err := open.AvailableNamed(ctx, testSpace, "docs")
	if err != nil {
		t.Fatalf("AvailableNamed: %v", err)
	}
	if got.Activated || got.Release.Version != "1.0.0" || len(got.Release.Inspection.Skills) != 1 {
		t.Fatalf("docs = %+v", got)
	}
	// Reading the ceiling activates nothing.
	if a, err := open.Activations.GetPluginActivation(ctx, testSpace, "docs"); err != nil || a != nil {
		t.Fatalf("activation after a read = %+v, %v", a, err)
	}
}

func TestAvailableNamedAgreesWithAvailable(t *testing.T) {
	s, catalog, _, _ := newActivationService(t, coreplugin.CurationOpen)
	ctx := context.Background()
	publishInto(t, catalog, "code-review", "1.0.0", skillOnly())
	if _, err := s.Activate(ctx, ActivateInput{SpaceID: testSpace, PluginName: "code-review", ActorID: testAdmin}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	publishInto(t, catalog, "code-review", "2.0.0", skillOnly())
	publishInto(t, catalog, "docs", "1.0.0", skillOnly())

	all, err := s.Available(ctx, testSpace)
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	for _, p := range all.Plugins {
		one, err := s.AvailableNamed(ctx, testSpace, p.Plugin.Name)
		if err != nil {
			t.Fatalf("AvailableNamed %s: %v", p.Plugin.Name, err)
		}
		if one.Release.Version != p.Release.Version || one.Activated != p.Activated {
			t.Fatalf("%s: named %s activated=%t, listed %s activated=%t",
				p.Plugin.Name, one.Release.Version, one.Activated, p.Release.Version, p.Activated)
		}
	}
}

func TestSearchMatchesEveryTermAndBoundsTheResult(t *testing.T) {
	s, catalog, _, _ := newActivationService(t, coreplugin.CurationOpen)
	ctx := context.Background()
	publishInto(t, catalog, "pdf-tools", "1.0.0", coreplugin.Inspection{Skills: []string{"extract-tables"}})
	publishInto(t, catalog, "review", "1.0.0", coreplugin.Inspection{
		Subagents: []coreplugin.Subagent{{Name: "security-reviewer"}},
	})
	for i := range SearchLimit + 5 {
		publishInto(t, catalog, fmt.Sprintf("bulk-%02d", i), "1.0.0", skillOnly())
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"TABLES", []string{"pdf-tools@1.0.0 activated=false"}},
		{"security reviewer", []string{"review@1.0.0 activated=false"}},
		{"pdf security", nil},
	}
	for _, tc := range cases {
		got, err := s.Search(ctx, testSpace, tc.query)
		if err != nil {
			t.Fatalf("Search %q: %v", tc.query, err)
		}
		if names := availableNames(t, got.Plugins); fmt.Sprint(names) != fmt.Sprint(tc.want) {
			t.Fatalf("Search %q = %v, want %v", tc.query, names, tc.want)
		}
		if got.Matches != len(tc.want) || got.Available != SearchLimit+7 {
			t.Fatalf("Search %q counts: matches %d, available %d", tc.query, got.Matches, got.Available)
		}
	}

	got, err := s.Search(ctx, testSpace, "bulk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got.Plugins) != SearchLimit || got.Matches != SearchLimit+5 {
		t.Fatalf("bulk: %d returned, %d matches", len(got.Plugins), got.Matches)
	}
}

func TestAvailableNeedsAnExistingSpace(t *testing.T) {
	s, _, _, _ := newActivationService(t, coreplugin.CurationOpen)
	if _, err := s.Available(context.Background(), "tm_missing"); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}
