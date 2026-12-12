package plugin

import (
	"fmt"
	"testing"
)

func autonomous(name, version string) EnvironmentEntry {
	return EnvironmentEntry{
		PluginName: name, Version: version, Digest: "sha256:" + name + version,
		Installer: EntryInstallerAutonomous, Scope: EntryScopeTask,
	}
}

func describe(entries []EnvironmentEntry) string {
	out := ""
	for _, e := range entries {
		out += fmt.Sprintf("%s@%s/%s/%s ", e.PluginName, e.Version, e.Installer, e.Scope)
	}
	return out
}

func TestNextEnvironmentEntriesRecordsBaselineCarriedAndStaged(t *testing.T) {
	carried := autonomous("pdf-tools", "1.0.0")
	base := &PluginEnvironment{Entries: []EnvironmentEntry{
		{PluginName: "review", Version: "0.9.0", Digest: "sha256:old", Installer: EntryInstallerBaseline, Scope: EntryScopeSpace},
		carried,
	}}
	loaded := []Pin{{PluginName: "review", Version: "1.0.0", Digest: "sha256:new"}, carried.Pin()}

	got := NextEnvironmentEntries(loaded, base, []EnvironmentEntry{autonomous("docs", "2.0.0")})
	want := "review@1.0.0/baseline/space pdf-tools@1.0.0/autonomous/task docs@2.0.0/autonomous/task "
	if describe(got) != want {
		t.Fatalf("entries = %s\nwant      %s", describe(got), want)
	}
	if got[1].Source != carried.Source || got[1].Digest != carried.Digest {
		t.Fatalf("a carried addition lost its provenance: %+v", got[1])
	}
}

func TestNextEnvironmentEntriesIsNilWithoutANewAddition(t *testing.T) {
	loaded := []Pin{{PluginName: "review", Version: "1.0.0", Digest: "sha256:r"}}
	if got := NextEnvironmentEntries(loaded, nil, nil); got != nil {
		t.Fatalf("nothing staged = %s", describe(got))
	}
	// Staging what the run already loaded adds nothing either.
	if got := NextEnvironmentEntries(loaded, nil, []EnvironmentEntry{autonomous("review", "2.0.0")}); got != nil {
		t.Fatalf("already loaded = %s", describe(got))
	}
}

func TestTaskAdditionsIgnoresTheBaseline(t *testing.T) {
	env := &PluginEnvironment{Entries: []EnvironmentEntry{
		{PluginName: "review", Installer: EntryInstallerBaseline, Scope: EntryScopeSpace},
		autonomous("pdf-tools", "1.0.0"),
	}}
	if got := env.TaskAdditions(); len(got) != 1 || got[0].PluginName != "pdf-tools" {
		t.Fatalf("additions = %s", describe(got))
	}
	var none *PluginEnvironment
	if none.TaskAdditions() != nil {
		t.Fatal("a Task with no head has no additions")
	}
}
