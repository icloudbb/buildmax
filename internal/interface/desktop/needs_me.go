package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/icloudbb/buildmax/internal/interface/auth"
	"github.com/icloudbb/buildmax/internal/interface/client"
)

// Home's "Waiting on you" section is Portal's needs-me section across every
// Space the person belongs to. What counts is the server's one definition
// (internal/service/needsme); this only gathers and shapes it. See
// docs/design/ui-experience-program.md, D6.

// needsMeShown bounds each merged group, matching the server's per-Space
// bound: Home lists what to act on next, and the total says how much more.
const needsMeShown = 10

// requestSummaryLimit keeps a request's one-line summary to a list row.
const requestSummaryLimit = 140

// NeedsMeIssuePayload is an owned Issue that needs its owner, and why:
// run_failed, awaiting_answer, or workflow_request. It opens in the Issues view.
type NeedsMeIssuePayload struct {
	Issue  IssueItemPayload `json:"issue"`
	Reason string           `json:"reason"`
}

// NeedsMeTaskPayload is a run waiting on the person. Desktop has no view for a
// Space run, so it opens in Portal at PortalPath.
type NeedsMeTaskPayload struct {
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
	ID        string `json:"id"`
	// Title is the run's own title. The view names a run by its origin when
	// it has one (an Issue, a Workflow step, a Schedule), as Portal does.
	Title      string `json:"title"`
	OriginKind string `json:"origin_kind"`
	OriginName string `json:"origin_name"`
	OriginStep int    `json:"origin_step"`
	At         string `json:"at"`
	Error      string `json:"error"`
	PortalPath string `json:"portal_path"`
}

// NeedsMeRequestPayload is a pending Workflow request, opened in Portal on
// its Workflow run, where it is answered.
type NeedsMeRequestPayload struct {
	SpaceID    string `json:"space_id"`
	SpaceName  string `json:"space_name"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	NodeID     string `json:"node_id"`
	Summary    string `json:"summary"`
	CreatedAt  string `json:"created_at"`
	PortalPath string `json:"portal_path"`
}

type NeedsMeIssueGroup struct {
	Items []NeedsMeIssuePayload `json:"items"`
	Total int                   `json:"total"`
}

type NeedsMeTaskGroup struct {
	Items []NeedsMeTaskPayload `json:"items"`
	Total int                  `json:"total"`
}

type NeedsMeRequestGroup struct {
	Items []NeedsMeRequestPayload `json:"items"`
	Total int                     `json:"total"`
}

// NeedsMePayload is the four groups across the person's Spaces. Warnings name
// the Spaces that could not be read, so a partial answer never passes for a
// whole one.
type NeedsMePayload struct {
	Issues   NeedsMeIssueGroup   `json:"issues"`
	Awaiting NeedsMeTaskGroup    `json:"awaiting"`
	Requests NeedsMeRequestGroup `json:"requests"`
	Failed   NeedsMeTaskGroup    `json:"failed"`
	Warnings []string            `json:"warnings"`
}

// ListNeedsMe gathers what waits on the signed-in person in every Space they
// belong to.
func (a *App) ListNeedsMe() (*NeedsMePayload, error) {
	c, token, _, err := issueSession()
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.requestContext()
	defer cancel()
	spaces, problems := c.ListNeedsMe(ctx, token)
	out := &NeedsMePayload{
		Issues:   NeedsMeIssueGroup{Items: []NeedsMeIssuePayload{}},
		Awaiting: NeedsMeTaskGroup{Items: []NeedsMeTaskPayload{}},
		Requests: NeedsMeRequestGroup{Items: []NeedsMeRequestPayload{}},
		Failed:   NeedsMeTaskGroup{Items: []NeedsMeTaskPayload{}},
		Warnings: []string{},
	}
	for _, p := range problems {
		out.Warnings = append(out.Warnings, p.Error())
	}
	// Every Space failing is a failure, not an empty answer.
	if len(spaces) == 0 && len(problems) > 0 {
		return nil, errors.New(strings.Join(out.Warnings, "; "))
	}
	for _, s := range spaces {
		n := s.NeedsMe
		for _, item := range n.AttentionIssues.Items {
			out.Issues.Items = append(out.Issues.Items, NeedsMeIssuePayload{
				Issue:  issueItemPayload(s.SpaceID, s.SpaceName, item.Issue),
				Reason: item.Reason,
			})
		}
		out.Issues.Total += n.AttentionIssues.Total
		for _, task := range n.AwaitingAnswerTasks.Items {
			out.Awaiting.Items = append(out.Awaiting.Items, needsMeTask(s, task))
		}
		out.Awaiting.Total += n.AwaitingAnswerTasks.Total
		for _, task := range n.FailedTasks.Items {
			out.Failed.Items = append(out.Failed.Items, needsMeTask(s, task))
		}
		out.Failed.Total += n.FailedTasks.Total
		for _, req := range n.WorkflowRequests.Items {
			out.Requests.Items = append(out.Requests.Items, NeedsMeRequestPayload{
				SpaceID:    s.SpaceID,
				SpaceName:  s.SpaceName,
				ID:         req.ID,
				Kind:       req.Kind,
				NodeID:     req.NodeID,
				Summary:    requestSummary(req),
				CreatedAt:  req.CreatedAt.UTC().Format(time.RFC3339),
				PortalPath: portalPath(s.SpaceID, "workflow-runs", req.WorkflowRunID),
			})
		}
		out.Requests.Total += n.WorkflowRequests.Total
	}
	// Newest first, except requests: the server lists those oldest first, the
	// one that has waited longest.
	sort.SliceStable(out.Issues.Items, func(i, j int) bool {
		return out.Issues.Items[i].Issue.UpdatedAt > out.Issues.Items[j].Issue.UpdatedAt
	})
	sort.SliceStable(out.Awaiting.Items, func(i, j int) bool { return out.Awaiting.Items[i].At > out.Awaiting.Items[j].At })
	sort.SliceStable(out.Failed.Items, func(i, j int) bool { return out.Failed.Items[i].At > out.Failed.Items[j].At })
	sort.SliceStable(out.Requests.Items, func(i, j int) bool {
		return out.Requests.Items[i].CreatedAt < out.Requests.Items[j].CreatedAt
	})
	out.Issues.Items = firstN(out.Issues.Items, needsMeShown)
	out.Awaiting.Items = firstN(out.Awaiting.Items, needsMeShown)
	out.Failed.Items = firstN(out.Failed.Items, needsMeShown)
	out.Requests.Items = firstN(out.Requests.Items, needsMeShown)
	return out, nil
}

// OpenInPortal opens a Portal page of the signed-in server in the system
// browser. Only a Portal route is accepted, so the view cannot be made to
// open an arbitrary address.
func (a *App) OpenInPortal(path string) error {
	if !strings.HasPrefix(path, "#/") {
		return fmt.Errorf("not a Portal route: %q", path)
	}
	info, err := auth.Info()
	if err != nil {
		return fmt.Errorf("read credentials: %w", err)
	}
	if !info.LoggedIn || info.ServerURL == "" {
		return errors.New("sign in to a BuildMax server to open Portal")
	}
	a.signIns.open(a.ctx, strings.TrimRight(info.ServerURL, "/")+"/"+path)
	return nil
}

func needsMeTask(s client.SpaceNeedsMe, task client.NeedsMeTask) NeedsMeTaskPayload {
	at := task.CreatedAt
	if task.EndedAt != nil {
		at = *task.EndedAt
	}
	out := NeedsMeTaskPayload{
		SpaceID:    s.SpaceID,
		SpaceName:  s.SpaceName,
		ID:         task.ID,
		Title:      task.Title,
		At:         at.UTC().Format(time.RFC3339),
		PortalPath: portalPath(s.SpaceID, "tasks", task.ID),
	}
	if task.ErrorMessage != nil {
		out.Error = *task.ErrorMessage
	}
	if task.Origin != nil {
		out.OriginKind = string(task.Origin.Kind)
		out.OriginName = task.Origin.Name
		out.OriginStep = task.Origin.Step
	}
	return out
}

// requestSummary is what a request asks, in one line: a human_input step's
// prompt, or the first question a step's Agent asked. Portal's section reads
// it the same way.
func requestSummary(req client.NeedsMeRequest) string {
	text := strings.TrimSpace(req.Prompt)
	if text == "" && len(req.Questions) > 0 {
		text = strings.TrimSpace(req.Questions[0].Question)
	}
	line := ""
	for part := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(part) != "" {
			line = strings.TrimSpace(part)
			break
		}
	}
	if r := []rune(line); len(r) > requestSummaryLimit {
		return string(r[:requestSummaryLimit-1]) + "…"
	}
	return line
}

// portalPath is a Portal hash route under a Space, as Portal's router builds it.
func portalPath(spaceID, collection, id string) string {
	return "#/spaces/" + url.PathEscape(spaceID) + "/" + collection + "/" + url.PathEscape(id)
}

func firstN[T any](items []T, n int) []T {
	if len(items) > n {
		return items[:n]
	}
	return items
}
