// Package schedule holds the cron and application logic for recurring Agent
// schedules. The domain model and its store contract live in
// internal/core/schedule; this package is where the cron library and timezone
// handling that core deliberately excludes belong.
package schedule

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
)

// standardParser accepts the five standard cron fields (minute, hour, day of
// month, month, day of week) and the @-descriptors. Seconds are intentionally
// not a field: the smallest schedule granularity is one minute.
var standardParser = cron.NewParser(
	cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// Validate reports whether a cron expression and IANA timezone are both usable.
// It is the check the write path runs so an invalid schedule is refused at
// creation rather than failing silently when the dispatcher first reaches it.
func Validate(cronExpr, timezone string) error {
	if _, err := time.LoadLocation(timezone); err != nil {
		return fmt.Errorf("timezone %q: %w", timezone, err)
	}
	if _, err := standardParser.Parse(cronExpr); err != nil {
		return fmt.Errorf("cron %q: %w", cronExpr, err)
	}
	return nil
}

// Next returns the first firing strictly after `after`, evaluated in the
// schedule's timezone so a wall-clock time survives DST, and returned in UTC to
// match how instants are stored and compared.
//
// Because the next time is computed from `after` rather than from a stale stored
// due time, a schedule the server missed while it was down fires once and
// resumes: the missed slots between the old due time and now are skipped rather
// than replayed.
func Next(cronExpr, timezone string, after time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("timezone %q: %w", timezone, err)
	}
	sched, err := standardParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, fmt.Errorf("cron %q: %w", cronExpr, err)
	}
	return sched.Next(after.In(loc)).UTC(), nil
}

// Field-error codes a schedule preview reports. A client words them in its own
// language; the message beside each is the English fallback.
const (
	CodeRequired        = "required"
	CodeInvalidCron     = "invalid_cron"
	CodeUnknownTimezone = "unknown_timezone"
)

// FieldError is one invalid schedule field, named by its wire name.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Preview is what a schedule would do before it is saved: every invalid field at
// once, or the next runs when both fields are valid.
type Preview struct {
	Errors   []FieldError `json:"errors"`
	NextRuns []time.Time  `json:"next_runs"`
}

// PreviewRuns checks a cron expression and timezone together and, when both are
// valid, lists the next n firings after `after` in UTC. It shares the parser and
// zone handling with Validate and Next so a preview never disagrees with a save.
// An empty timezone is reported rather than read as UTC, because
// time.LoadLocation would accept it silently.
func PreviewRuns(cronExpr, timezone string, after time.Time, n int) Preview {
	out := Preview{Errors: []FieldError{}, NextRuns: []time.Time{}}
	var sched cron.Schedule
	switch {
	case cronExpr == "":
		out.Errors = append(out.Errors, FieldError{Field: "cron_expr", Code: CodeRequired, Message: "Enter a cron expression."})
	default:
		parsed, err := standardParser.Parse(cronExpr)
		if err != nil {
			out.Errors = append(out.Errors, FieldError{Field: "cron_expr", Code: CodeInvalidCron,
				Message: "This is not a cron expression. Use five fields: minute hour day-of-month month day-of-week, such as 0 9 * * 1."})
		} else {
			sched = parsed
		}
	}
	var loc *time.Location
	switch {
	case timezone == "":
		out.Errors = append(out.Errors, FieldError{Field: "timezone", Code: CodeRequired, Message: "Enter a timezone."})
	default:
		l, err := time.LoadLocation(timezone)
		if err != nil {
			out.Errors = append(out.Errors, FieldError{Field: "timezone", Code: CodeUnknownTimezone,
				Message: "This is not a known timezone. Use an IANA name, such as Asia/Shanghai."})
		} else {
			loc = l
		}
	}
	if len(out.Errors) > 0 {
		return out
	}
	t := after.In(loc)
	for range n {
		t = sched.Next(t)
		if t.IsZero() {
			break
		}
		out.NextRuns = append(out.NextRuns, t.UTC())
	}
	return out
}
