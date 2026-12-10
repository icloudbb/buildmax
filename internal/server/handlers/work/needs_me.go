package work

import (
	"net/http"

	coreissue "github.com/icloudbb/buildmax/internal/core/issue"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
	coreworkflow "github.com/icloudbb/buildmax/internal/core/workflow"
	"github.com/icloudbb/buildmax/internal/server/httputil"
	"github.com/icloudbb/buildmax/internal/service/needsme"
)

// Every item names the Space it waits in, so a reader can label it and link
// to its Space-scoped page without a lookup of its own.

type needsMeIssue struct {
	SpaceID   string        `json:"space_id"`
	SpaceName string        `json:"space_name"`
	Issue     IssueResponse `json:"issue"`
	// Reason is why the Issue needs its owner: run_failed, awaiting_answer,
	// or workflow_request.
	Reason string `json:"reason"`
}

type needsMeTask struct {
	SpaceID   string       `json:"space_id"`
	SpaceName string       `json:"space_name"`
	Task      TaskResponse `json:"task"`
}

type needsMeRequest struct {
	SpaceID   string                  `json:"space_id"`
	SpaceName string                  `json:"space_name"`
	Request   workflowRequestResponse `json:"request"`
}

// needsMeGroup carries at most needsme.GroupLimit items; Total above their
// count says there are more.
type needsMeGroup[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

type needsMeResponse struct {
	AttentionIssues     needsMeGroup[needsMeIssue]   `json:"attention_issues"`
	FailedTasks         needsMeGroup[needsMeTask]    `json:"failed_tasks"`
	AwaitingAnswerTasks needsMeGroup[needsMeTask]    `json:"awaiting_answer_tasks"`
	WorkflowRequests    needsMeGroup[needsMeRequest] `json:"workflow_requests"`
}

// needsMeHandler serves what waits on the caller in every Space they belong
// to. The service owns what counts and how Spaces merge; this only shapes it.
func (h *Handler) needsMeHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.guard().UserAndStore(w, r, h.cfg.Issues, "issues not configured")
	if !ok {
		return
	}
	result, err := h.needsMe.NeedsMe(r.Context(), userID)
	if err != nil {
		if httputil.WriteServiceError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "needs_me")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, needsMeResponse{
		AttentionIssues: shapeGroup(result.AttentionIssues, func(e needsme.Entry[coreissue.Attention]) needsMeIssue {
			return needsMeIssue{SpaceID: e.SpaceID, SpaceName: e.SpaceName, Issue: issueToResponse(e.Item.Issue), Reason: string(e.Item.Reason)}
		}),
		FailedTasks:         shapeGroup(result.FailedTasks, needsMeTaskOf),
		AwaitingAnswerTasks: shapeGroup(result.AwaitingAnswerTasks, needsMeTaskOf),
		WorkflowRequests: shapeGroup(result.WorkflowRequests, func(e needsme.Entry[coreworkflow.Request]) needsMeRequest {
			return needsMeRequest{SpaceID: e.SpaceID, SpaceName: e.SpaceName, Request: workflowRequestToResponse(e.Item)}
		}),
	})
}

func needsMeTaskOf(e needsme.Entry[coretask.Task]) needsMeTask {
	return needsMeTask{SpaceID: e.SpaceID, SpaceName: e.SpaceName, Task: taskToResponse(e.Item)}
}

// shapeGroup maps a group's entries. An empty group is an empty list, not
// null, so a client renders "nothing waiting" without a special case.
func shapeGroup[T, R any](group needsme.Group[T], shape func(needsme.Entry[T]) R) needsMeGroup[R] {
	out := needsMeGroup[R]{Items: make([]R, len(group.Items)), Total: group.Total}
	for i, entry := range group.Items {
		out.Items[i] = shape(entry)
	}
	return out
}
