package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	schedstore "github.com/icloudbb/buildmax/internal/infra/localschedulestore"
	"github.com/icloudbb/buildmax/internal/service/schedule"
)

func TestApplyFireSuccessAdvancesAndResets(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rec := &schedstore.Record{
		CronExpr:            "0 9 * * *", // daily 09:00
		Timezone:            "UTC",
		Enabled:             true,
		ConsecutiveFailures: 3,
	}
	applyFire(rec, now, nil)
	if !rec.LastFireAt.Equal(now) {
		t.Fatalf("LastFireAt = %v, want %v", rec.LastFireAt, now)
	}
	if rec.ConsecutiveFailures != 0 {
		t.Fatalf("ConsecutiveFailures = %d, want 0 after success", rec.ConsecutiveFailures)
	}
	want := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	if !rec.NextFireAt.Equal(want) {
		t.Fatalf("NextFireAt = %v, want %v", rec.NextFireAt, want)
	}
	if !rec.Enabled {
		t.Fatal("task should stay enabled after a good fire")
	}
}

func TestApplyFirePausesAfterMaxFailures(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rec := &schedstore.Record{
		CronExpr:            "0 9 * * *",
		Timezone:            "UTC",
		Enabled:             true,
		ConsecutiveFailures: maxScheduleFailures - 1,
	}
	applyFire(rec, now, errors.New("no model"))
	if rec.ConsecutiveFailures != maxScheduleFailures {
		t.Fatalf("ConsecutiveFailures = %d, want %d", rec.ConsecutiveFailures, maxScheduleFailures)
	}
	if rec.Enabled {
		t.Fatal("task should pause once it reaches the failure ceiling")
	}
	// Even a paused task keeps a sensible next fire for the UI to show.
	if rec.NextFireAt.IsZero() {
		t.Fatal("NextFireAt should still advance on a failed fire")
	}
}

func TestApplyFireCountsUpBeforeCeiling(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rec := &schedstore.Record{CronExpr: "0 9 * * *", Timezone: "UTC", Enabled: true}
	applyFire(rec, now, errors.New("boom"))
	if rec.ConsecutiveFailures != 1 || !rec.Enabled {
		t.Fatalf("after one failure: failures=%d enabled=%v", rec.ConsecutiveFailures, rec.Enabled)
	}
}

func TestRecomputeNextPausesOnBadCron(t *testing.T) {
	rec := &schedstore.Record{CronExpr: "not a cron", Timezone: "UTC", Enabled: true}
	recomputeNext(rec, time.Now())
	if rec.Enabled {
		t.Fatal("an unparseable stored cron should pause the task")
	}
}

func TestCreateScheduledTaskValidates(t *testing.T) {
	a := &App{}
	// Every case must fail before CreateScheduledTask reaches the store, so the
	// test needs no BUILDMAX_HOME: validation runs before resolveWorkingDir, which
	// runs before the store write.
	cases := []struct {
		name                               string
		workingDir, prompt, cron, timezone string
	}{
		{"no prompt", "", "", "0 9 * * *", "UTC"},
		{"no cron", "", "do it", "", "UTC"},
		{"no timezone", "", "do it", "0 9 * * *", ""},
		{"bad cron", "", "do it", "not a cron", "UTC"},
		{"bad timezone", "", "do it", "0 9 * * *", "Mars/Phobos"},
		{"missing dir", "/no/such/dir/buildmax-schedule-test", "do it", "0 9 * * *", "UTC"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := a.CreateScheduledTask(tc.workingDir, "", tc.prompt, tc.cron, tc.timezone, ""); err == nil {
				t.Fatal("want validation error, got nil")
			}
		})
	}
}

func TestCheckScheduledTaskReportsEveryFieldOrTheNextRuns(t *testing.T) {
	a := &App{}
	ok := a.CheckScheduledTask("summarize", "0 9 * * *", "Asia/Shanghai")
	if len(ok.Errors) != 0 || len(ok.NextRuns) != schedulePreviewCount {
		t.Fatalf("valid check = %+v, want %d runs and no errors", ok, schedulePreviewCount)
	}
	for i := 1; i < len(ok.NextRuns); i++ {
		if !ok.NextRuns[i].After(ok.NextRuns[i-1]) {
			t.Fatalf("runs not strictly increasing: %v", ok.NextRuns)
		}
	}

	// The audit's empty submit, then its wordy cron: every field at once.
	bad := a.CheckScheduledTask("  ", "every 5 minutes", "")
	got := map[string]string{}
	for _, fe := range bad.Errors {
		got[fe.Field] = fe.Code
	}
	want := map[string]string{
		"prompt":    schedule.CodeRequired,
		"cron_expr": schedule.CodeInvalidCron,
		"timezone":  schedule.CodeRequired,
	}
	if len(got) != len(want) {
		t.Fatalf("errors = %+v, want %v", bad.Errors, want)
	}
	for field, code := range want {
		if got[field] != code {
			t.Errorf("%s code = %q, want %q", field, got[field], code)
		}
	}
	if len(bad.NextRuns) != 0 {
		t.Errorf("an invalid cadence previewed runs: %v", bad.NextRuns)
	}
}

func TestResolveWorkingDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory: %v", err)
	}
	if got, err := resolveWorkingDir("  "); err != nil || got != home {
		t.Fatalf("blank dir = (%q, %v), want home %q", got, err, home)
	}
	dir := t.TempDir()
	if got, err := resolveWorkingDir(dir); err != nil || got != dir {
		t.Fatalf("existing dir = (%q, %v), want %q", got, err, dir)
	}
	if _, err := resolveWorkingDir(filepath.Join(dir, "nope")); err == nil {
		t.Fatal("want error for a missing directory")
	}
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWorkingDir(file); err == nil {
		t.Fatal("want error for a path that is a file, not a directory")
	}
}

func TestSetAllScheduledTasksEnabled(t *testing.T) {
	a, _ := scheduleApp(t)
	now := time.Now().UTC()
	store := a.ensureScheduleStore()
	for _, r := range []schedstore.Record{
		{ID: "a", Model: "Luna", Destination: "local", CronExpr: "0 9 * * *", Timezone: "UTC", Enabled: true, CreatedAt: now},
		{ID: "b", Model: "Luna", Destination: "local", CronExpr: "0 9 * * *", Timezone: "UTC", Enabled: false, CreatedAt: now},
	} {
		if err := store.Add(r); err != nil {
			t.Fatalf("Add %s: %v", r.ID, err)
		}
	}

	paused, err := a.SetAllScheduledTasksEnabled(false)
	if err != nil {
		t.Fatalf("pause all: %v", err)
	}
	for _, p := range paused {
		if p.Enabled {
			t.Fatalf("task %s still enabled after pause all", p.ID)
		}
	}

	enabled, err := a.SetAllScheduledTasksEnabled(true)
	if err != nil {
		t.Fatalf("enable all: %v", err)
	}
	for _, p := range enabled {
		if !p.Enabled {
			t.Fatalf("task %s still paused after enable all", p.ID)
		}
		if p.NextFireAt == "" {
			t.Fatalf("task %s has no next fire after enable all", p.ID)
		}
	}
}

func TestScheduledTaskPayloadFormatsTimes(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p := scheduledTaskPayload(schedstore.Record{
		ID:         "t1",
		WorkingDir: "/tmp/p1",
		CronExpr:   "0 9 * * *",
		Timezone:   "UTC",
		Enabled:    true,
		NextFireAt: now,
		CreatedAt:  now,
		UpdatedAt:  now,
		// LastFireAt left zero.
	})
	if p.NextFireAt != "2026-01-01T09:00:00Z" {
		t.Fatalf("NextFireAt = %q", p.NextFireAt)
	}
	if p.LastFireAt != "" {
		t.Fatalf("LastFireAt = %q, want empty for an unfired task", p.LastFireAt)
	}
}
