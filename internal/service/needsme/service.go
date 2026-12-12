// Package needsme answers one question for one person: what is waiting on
// them, in every Space they belong to. It is the single definition Portal's
// landing page and Desktop's Home both read, so neither recombines list
// filters or merges Spaces of its own. See
// docs/design/portal-navigation-and-space-context.md, "Landing on the work
// that needs you".
package needsme

import (
	"context"
	"slices"
	"time"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreissue "github.com/icloudbb/buildmax/internal/core/issue"
	corespace "github.com/icloudbb/buildmax/internal/core/space"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
	coreworkflow "github.com/icloudbb/buildmax/internal/core/workflow"
)

// GroupLimit bounds every group. A landing page lists what to act on next;
// the total says how much more there is.
const GroupLimit = 10

var ErrNotConfigured = apierr.New(apierr.KindNotConfigured, "issues not configured")

// The narrow reads this service needs. Each store owns its query; this
// package owns which of them make up "needs me".
type (
	IssueReader interface {
		ListIssuesNeedingOwner(ctx context.Context, spaceID, ownerID string, limit int) ([]coreissue.Attention, int, error)
	}
	TaskReader interface {
		ListTasksWaitingOn(ctx context.Context, spaceID, userID string, wait coretask.Wait, limit int) ([]coretask.Task, int, error)
	}
	RequestReader interface {
		ListPendingWorkflowRequestsBySpace(ctx context.Context, spaceID string, limit, offset int) ([]coreworkflow.Request, int, error)
	}
	SpaceReader interface {
		ListSpacesByUser(ctx context.Context, userID string) ([]corespace.Space, error)
		ListSpaceMembers(ctx context.Context, spaceID string) ([]corespace.Member, error)
	}
)

type Service struct {
	Issues IssueReader
	// Tasks and Requests may be nil on a deployment without them, which
	// leaves their groups empty rather than failing the read.
	Tasks    TaskReader
	Requests RequestReader
	Spaces   SpaceReader
}

// Entry is one item and the Space it waits in.
type Entry[T any] struct {
	SpaceID   string
	SpaceName string
	Item      T
}

// Group is up to GroupLimit entries and how many matched in all.
type Group[T any] struct {
	Items []Entry[T]
	Total int
}

// Result is the four groups. A run is listed once: when the Issue it was
// started on is listed for that run's failure or question, the Issue stands for
// it, as a Workflow run stands for its steps' Tasks.
type Result struct {
	// AttentionIssues are open Issues the caller owns whose latest run failed
	// or awaits an answer, or that have a pending Workflow request; most
	// recently updated first.
	AttentionIssues Group[coreissue.Attention]
	// FailedTasks and AwaitingAnswerTasks are the caller's Tasks whose latest
	// run failed, or ended on questions; most recently ended first. "The
	// caller's" is created by them, requested by them through a Space
	// Assistant, or started on an Issue they own.
	FailedTasks         Group[coretask.Task]
	AwaitingAnswerTasks Group[coretask.Task]
	// WorkflowRequests are every pending request in each Space where the
	// caller may answer them, oldest first: no request names a responder, and
	// the first answer wins.
	WorkflowRequests Group[coreworkflow.Request]
}

// NeedsMe returns what waits on userID across every Space they belong to.
// Each Space contributes its own first GroupLimit items in the order its
// store returns them, so merging in that order and cutting at GroupLimit
// yields the true first GroupLimit across Spaces.
func (s *Service) NeedsMe(ctx context.Context, userID string) (*Result, error) {
	if s.Issues == nil || s.Spaces == nil {
		return nil, ErrNotConfigured
	}
	spaces, err := s.Spaces.ListSpacesByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &Result{}
	for _, space := range spaces {
		if err := s.addSpace(ctx, out, space, userID); err != nil {
			return nil, err
		}
	}
	finish(&out.AttentionIssues, func(a, b coreissue.Attention) int {
		return b.Issue.UpdatedAt.Compare(a.Issue.UpdatedAt)
	})
	finish(&out.FailedTasks, newestEnded)
	finish(&out.AwaitingAnswerTasks, newestEnded)
	finish(&out.WorkflowRequests, func(a, b coreworkflow.Request) int {
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	return out, nil
}

func (s *Service) addSpace(ctx context.Context, out *Result, space corespace.Space, userID string) error {
	members, err := s.Spaces.ListSpaceMembers(ctx, space.ID)
	if err != nil {
		return err
	}
	role := corespace.EffectiveRoleOf(members, userID)
	if role == "" {
		// Removed since the Space list was read: nothing there is theirs.
		return nil
	}
	issues, total, err := s.Issues.ListIssuesNeedingOwner(ctx, space.ID, userID, GroupLimit)
	if err != nil {
		return err
	}
	add(&out.AttentionIssues, space, issues, total)
	if s.Tasks != nil {
		for _, wait := range []struct {
			kind   coretask.Wait
			reason coreissue.AttentionReason
			group  *Group[coretask.Task]
		}{
			{coretask.WaitFailed, coreissue.AttentionRunFailed, &out.FailedTasks},
			{coretask.WaitAnswer, coreissue.AttentionAwaitingAnswer, &out.AwaitingAnswerTasks},
		} {
			tasks, total, err := s.Tasks.ListTasksWaitingOn(ctx, space.ID, userID, wait.kind, GroupLimit)
			if err != nil {
				return err
			}
			kept := withoutListedIssues(tasks, issues, wait.reason)
			add(wait.group, space, kept, total-(len(tasks)-len(kept)))
		}
	}
	if s.Requests != nil && corespace.Allows(role, corespace.ActionRunWorkflow) {
		requests, total, err := s.Requests.ListPendingWorkflowRequestsBySpace(ctx, space.ID, GroupLimit, 0)
		if err != nil {
			return err
		}
		add(&out.WorkflowRequests, space, requests, total)
	}
	return nil
}

// withoutListedIssues drops the Tasks started on an Issue listed for the same
// reason, so a failed or asking Issue run is not counted twice. Only the
// Issues within GroupLimit are known here, so past that bound a run can still
// appear beside its Issue.
func withoutListedIssues(tasks []coretask.Task, issues []coreissue.Attention, reason coreissue.AttentionReason) []coretask.Task {
	listed := make(map[string]bool, len(issues))
	for _, a := range issues {
		if a.Reason == reason {
			listed[a.Issue.ID] = true
		}
	}
	kept := tasks[:0:0]
	for _, task := range tasks {
		if task.IssueID != nil && listed[*task.IssueID] {
			continue
		}
		kept = append(kept, task)
	}
	return kept
}

func add[T any](group *Group[T], space corespace.Space, items []T, total int) {
	for _, item := range items {
		group.Items = append(group.Items, Entry[T]{SpaceID: space.ID, SpaceName: space.Name, Item: item})
	}
	group.Total += total
}

// finish orders a merged group and keeps its first GroupLimit entries. The
// sort is stable, so ties keep the Spaces' own order.
func finish[T any](group *Group[T], order func(a, b T) int) {
	slices.SortStableFunc(group.Items, func(a, b Entry[T]) int { return order(a.Item, b.Item) })
	if len(group.Items) > GroupLimit {
		group.Items = group.Items[:GroupLimit]
	}
}

func newestEnded(a, b coretask.Task) int {
	return endedAt(b).Compare(endedAt(a))
}

func endedAt(task coretask.Task) time.Time {
	if task.EndedAt == nil {
		return time.Time{}
	}
	return *task.EndedAt
}
