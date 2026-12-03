package schedule

import (
	"testing"
	"time"
)

func TestNextEvaluatesInTimezoneAndReturnsUTC(t *testing.T) {
	// 09:00 daily in Shanghai (UTC+8) is 01:00 UTC.
	after := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	next, err := Next("0 9 * * *", "Asia/Shanghai", after)
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	want := time.Date(2000, 1, 1, 1, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Errorf("Next = %v, want %v (09:00 Shanghai in UTC)", next, want)
	}
	if next.Location() != time.UTC {
		t.Errorf("Next location = %v, want UTC", next.Location())
	}
}

func TestNextIsStrictlyAfter(t *testing.T) {
	at := time.Date(2000, 1, 1, 9, 0, 0, 0, time.UTC)
	next, err := Next("0 * * * *", "UTC", at)
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if !next.After(at) {
		t.Errorf("Next(%v) = %v, want a time strictly after", at, next)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate("0 9 * * *", "Asia/Shanghai"); err != nil {
		t.Errorf("a valid schedule was rejected: %v", err)
	}
	if err := Validate("nonsense", "UTC"); err == nil {
		t.Error("an invalid cron expression was accepted")
	}
	if err := Validate("0 9 * * *", "Mars/Phobos"); err == nil {
		t.Error("an unknown timezone was accepted")
	}
}

func TestPreviewRunsReportsEveryInvalidFieldAtOnce(t *testing.T) {
	// The audit's reproduction: both fields wrong must come back together.
	got := PreviewRuns("every monday", "Shanghai", time.Now(), 5)
	if len(got.NextRuns) != 0 {
		t.Errorf("NextRuns = %v, want none for an invalid schedule", got.NextRuns)
	}
	want := map[string]string{"cron_expr": CodeInvalidCron, "timezone": CodeUnknownTimezone}
	if len(got.Errors) != len(want) {
		t.Fatalf("Errors = %+v, want one per field", got.Errors)
	}
	for _, e := range got.Errors {
		if want[e.Field] != e.Code {
			t.Errorf("field %s code = %q, want %q", e.Field, e.Code, want[e.Field])
		}
		if e.Message == "" {
			t.Errorf("field %s has no message", e.Field)
		}
	}
}

func TestPreviewRunsRequiresBothFields(t *testing.T) {
	got := PreviewRuns("", "", time.Now(), 5)
	if len(got.Errors) != 2 || got.Errors[0].Code != CodeRequired || got.Errors[1].Code != CodeRequired {
		t.Fatalf("Errors = %+v, want both fields required", got.Errors)
	}
}

func TestPreviewRunsListsUpcomingRunsInUTC(t *testing.T) {
	// Mondays 09:00 Shanghai, from Saturday 2000-01-01: 2000-01-03 01:00 UTC first.
	after := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	got := PreviewRuns("0 9 * * 1", "Asia/Shanghai", after, 3)
	if len(got.Errors) != 0 {
		t.Fatalf("Errors = %+v, want none", got.Errors)
	}
	want := []time.Time{
		time.Date(2000, 1, 3, 1, 0, 0, 0, time.UTC),
		time.Date(2000, 1, 10, 1, 0, 0, 0, time.UTC),
		time.Date(2000, 1, 17, 1, 0, 0, 0, time.UTC),
	}
	if len(got.NextRuns) != len(want) {
		t.Fatalf("NextRuns = %v, want %v", got.NextRuns, want)
	}
	for i := range want {
		if !got.NextRuns[i].Equal(want[i]) || got.NextRuns[i].Location() != time.UTC {
			t.Errorf("NextRuns[%d] = %v, want %v in UTC", i, got.NextRuns[i], want[i])
		}
	}
}
