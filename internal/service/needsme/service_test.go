package needsme

import (
	"context"
	"fmt"
	"testing"
	"time"

	coreissue "github.com/icloudbb/buildmax/internal/core/issue"
	corespace "github.com/icloudbb/buildmax/internal/core/space"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
	coreworkflow "github.com/icloudbb/buildmax/internal/core/workflow"
)

var base = time.Unix(1_700_000_000, 0).UTC()

// fakeSpace is what one Space holds for the caller, each list in the store's
// own order.
type fakeSpace struct {
	space    corespace.Space
	members  []corespace.Member
	issues   []coreissue.Attention
	failed   []coretask.Task
	answer   []coretask.Task
	requests []coreworkflow.Request
	// moreIssues are matches past the listed issues, counted in the total.
	moreIssues int
}

type fakeReads struct {
	spaces []fakeSpace
	limits []int
}

func (f *fakeReads) find(id string) *fakeSpace {
	for i := range f.spaces {
		if f.spaces[i].space.ID == id {
			return &f.spaces[i]
		}
	}
	return nil
}

func (f *fakeReads) ListSpacesByUser(context.Context, string) ([]corespace.Space, error) {
	out := make([]corespace.Space, len(f.spaces))
	for i, s := range f.spaces {
		out[i] = s.space
	}
	return out, nil
}

func (f *fakeReads) ListSpaceMembers(_ context.Context, spaceID string) ([]corespace.Member, error) {
	return f.find(spaceID).members, nil
}

func (f *fakeReads) ListIssuesNeedingOwner(_ context.Context, spaceID, _ string, limit int) ([]coreissue.Attention, int, error) {
	f.limits = append(f.limits, limit)
	s := f.find(spaceID)
	return s.issues, len(s.issues) + s.moreIssues, nil
}

func (f *fakeReads) ListTasksWaitingOn(_ context.Context, spaceID, _ string, wait coretask.Wait, limit int) ([]coretask.Task, int, error) {
	f.limits = append(f.limits, limit)
	s := f.find(spaceID)
	if wait == coretask.WaitFailed {
		return s.failed, len(s.failed), nil
	}
	return s.answer, len(s.answer), nil
}

func (f *fakeReads) ListPendingWorkflowRequestsBySpace(_ context.Context, spaceID string, limit, _ int) ([]coreworkflow.Request, int, error) {
	f.limits = append(f.limits, limit)
	s := f.find(spaceID)
	return s.requests, len(s.requests), nil
}

func member(userID, role string) []corespace.Member {
	return []corespace.Member{{UserID: userID, Role: role}}
}

func ended(id string, minutes int) coretask.Task {
	at := base.Add(time.Duration(minutes) * time.Minute)
	return coretask.Task{ID: id, EndedAt: &at}
}

// The N1 case: nothing waits in the Space a member lands in, while their work
// waits in others. Every Space's items come back, each naming its Space,
// merged in the order each group promises.
func TestNeedsMeMergesEverySpaceTheCallerBelongsTo(t *testing.T) {
	reads := &fakeReads{spaces: []fakeSpace{
		{space: corespace.Space{ID: "tm_personal", Name: "My Space"}, members: member("u_alice", corespace.RoleOwner)},
		{
			space:   corespace.Space{ID: "tm_qa", Name: "QA"},
			members: member("u_alice", corespace.RoleMember),
			issues: []coreissue.Attention{
				{Issue: coreissue.Issue{ID: "i_new", UpdatedAt: base.Add(time.Hour)}, Reason: coreissue.AttentionRunFailed},
			},
			failed:   []coretask.Task{ended("t_qa_failed", 5)},
			answer:   []coretask.Task{ended("t_qa_asking", 1)},
			requests: []coreworkflow.Request{{ID: "wrq_qa", CreatedAt: base.Add(2 * time.Minute)}},
		},
		{
			space:   corespace.Space{ID: "tm_ops", Name: "Ops"},
			members: member("u_alice", corespace.RoleAdmin),
			issues: []coreissue.Attention{
				{Issue: coreissue.Issue{ID: "i_old", UpdatedAt: base}, Reason: coreissue.AttentionAwaitingAnswer},
			},
			failed:     []coretask.Task{ended("t_ops_failed", 9)},
			requests:   []coreworkflow.Request{{ID: "wrq_ops", CreatedAt: base}},
			moreIssues: 3,
		},
	}}
	svc := &Service{Issues: reads, Tasks: reads, Requests: reads, Spaces: reads}
	got, err := svc.NeedsMe(t.Context(), "u_alice")
	if err != nil {
		t.Fatalf("NeedsMe: %v", err)
	}

	if ids := entryIDs(got.AttentionIssues, func(a coreissue.Attention) string { return a.Issue.ID }); ids != "[QA/i_new Ops/i_old]" {
		t.Errorf("attention issues = %s, want most recently updated first", ids)
	}
	if got.AttentionIssues.Total != 5 {
		t.Errorf("attention total = %d, want each Space's total summed (1 + 4)", got.AttentionIssues.Total)
	}
	if ids := entryIDs(got.FailedTasks, taskID); ids != "[Ops/t_ops_failed QA/t_qa_failed]" {
		t.Errorf("failed = %s, want most recently ended first", ids)
	}
	if ids := entryIDs(got.AwaitingAnswerTasks, taskID); ids != "[QA/t_qa_asking]" {
		t.Errorf("awaiting answer = %s", ids)
	}
	if ids := entryIDs(got.WorkflowRequests, func(r coreworkflow.Request) string { return r.ID }); ids != "[Ops/wrq_ops QA/wrq_qa]" {
		t.Errorf("requests = %s, want oldest first", ids)
	}
	if e := got.FailedTasks.Items[0]; e.SpaceID != "tm_ops" {
		t.Errorf("entry space id = %q, want tm_ops", e.SpaceID)
	}
	for _, limit := range reads.limits {
		if limit != GroupLimit {
			t.Errorf("a group was read with limit %d, want %d", limit, GroupLimit)
		}
	}
}

// Each Space contributes up to GroupLimit; the merged group keeps the first
// GroupLimit across them and the whole total.
func TestNeedsMeBoundsTheMergedGroup(t *testing.T) {
	var a, b []coretask.Task
	for i := range GroupLimit {
		a = append(a, ended(fmt.Sprintf("t_a%02d", i), 100-2*i)) // even minutes, newest first
		b = append(b, ended(fmt.Sprintf("t_b%02d", i), 99-2*i))  // odd minutes, interleaved
	}
	reads := &fakeReads{spaces: []fakeSpace{
		{space: corespace.Space{ID: "tm_a", Name: "A"}, members: member("u_alice", corespace.RoleMember), failed: a},
		{space: corespace.Space{ID: "tm_b", Name: "B"}, members: member("u_alice", corespace.RoleMember), failed: b},
	}}
	got, err := (&Service{Issues: reads, Tasks: reads, Spaces: reads}).NeedsMe(t.Context(), "u_alice")
	if err != nil {
		t.Fatalf("NeedsMe: %v", err)
	}
	if len(got.FailedTasks.Items) != GroupLimit || got.FailedTasks.Total != 2*GroupLimit {
		t.Fatalf("failed = %d items of %d, want %d of %d", len(got.FailedTasks.Items), got.FailedTasks.Total, GroupLimit, 2*GroupLimit)
	}
	if first, last := got.FailedTasks.Items[0].Item.ID, got.FailedTasks.Items[GroupLimit-1].Item.ID; first != "t_a00" || last != "t_b04" {
		t.Errorf("kept %s..%s, want the newest across both Spaces, t_a00..t_b04", first, last)
	}
}

// An unknown stored role is refused Workflow requests like any unknown role,
// and a Space the caller left after the list was read shows them nothing.
func TestNeedsMeHonorsEachSpaceRole(t *testing.T) {
	reads := &fakeReads{spaces: []fakeSpace{
		{
			space:    corespace.Space{ID: "tm_unknown", Name: "Unknown role"},
			members:  member("u_alice", "viewer"),
			requests: []coreworkflow.Request{{ID: "wrq_hidden"}},
		},
		{
			space:   corespace.Space{ID: "tm_left", Name: "Left"},
			members: member("u_bob", corespace.RoleOwner),
			issues:  []coreissue.Attention{{Issue: coreissue.Issue{ID: "i_not_hers"}}},
		},
	}}
	got, err := (&Service{Issues: reads, Requests: reads, Spaces: reads}).NeedsMe(t.Context(), "u_alice")
	if err != nil {
		t.Fatalf("NeedsMe: %v", err)
	}
	if got.WorkflowRequests.Total != 0 || got.AttentionIssues.Total != 0 {
		t.Fatalf("got requests %+v and issues %+v, want neither", got.WorkflowRequests, got.AttentionIssues)
	}
}

// A deployment without Tasks or Workflows still answers, with those groups
// empty rather than the whole read failing.
func TestNeedsMeWithoutTasksOrWorkflows(t *testing.T) {
	reads := &fakeReads{spaces: []fakeSpace{
		{space: corespace.Space{ID: "tm_1"}, members: member("u_alice", corespace.RoleMember)},
	}}
	got, err := (&Service{Issues: reads, Spaces: reads}).NeedsMe(t.Context(), "u_alice")
	if err != nil {
		t.Fatalf("NeedsMe: %v", err)
	}
	if got.FailedTasks.Total != 0 || got.AwaitingAnswerTasks.Total != 0 || got.WorkflowRequests.Total != 0 {
		t.Fatalf("got %+v, want empty run and request groups", got)
	}
}

func taskID(task coretask.Task) string { return task.ID }

func entryIDs[T any](group Group[T], id func(T) string) string {
	out := make([]string, len(group.Items))
	for i, e := range group.Items {
		out[i] = e.SpaceName + "/" + id(e.Item)
	}
	return fmt.Sprint(out)
}

// The P5 case: an Issue whose latest run failed, and that run itself. The
// Issue stands for the run, so the five things to resolve read as five.
func TestNeedsMeListsAnIssueRunOnceAsItsIssue(t *testing.T) {
	issueID, otherID := "i_blocked", "i_elsewhere"
	onIssue := func(task coretask.Task, id string) coretask.Task { task.IssueID = &id; return task }
	reads := &fakeReads{spaces: []fakeSpace{{
		space:   corespace.Space{ID: "tm_qa", Name: "QA"},
		members: member("u_alice", corespace.RoleOwner),
		issues: []coreissue.Attention{
			{Issue: coreissue.Issue{ID: issueID, UpdatedAt: base}, Reason: coreissue.AttentionRunFailed},
			{Issue: coreissue.Issue{ID: otherID, UpdatedAt: base}, Reason: coreissue.AttentionWorkflowRequest},
		},
		failed: []coretask.Task{
			onIssue(ended("t_issue_run", 3), issueID),
			// Its Issue is listed for a Workflow request, not this failure.
			onIssue(ended("t_other_issue", 2), otherID),
			ended("t_standalone", 1),
		},
		answer: []coretask.Task{onIssue(ended("t_asks", 4), issueID)},
	}}}
	svc := &Service{Issues: reads, Tasks: reads, Spaces: reads}
	got, err := svc.NeedsMe(t.Context(), "u_alice")
	if err != nil {
		t.Fatalf("NeedsMe: %v", err)
	}
	if ids := entryIDs(got.FailedTasks, taskID); ids != "[QA/t_other_issue QA/t_standalone]" {
		t.Errorf("failed = %s, want the listed Issue's run left out", ids)
	}
	if got.FailedTasks.Total != 2 {
		t.Errorf("failed total = %d, want 2", got.FailedTasks.Total)
	}
	// The Issue is listed for its failure, not a question, so an asking run on
	// it still shows.
	if ids := entryIDs(got.AwaitingAnswerTasks, taskID); ids != "[QA/t_asks]" {
		t.Errorf("awaiting answer = %s", ids)
	}
}
