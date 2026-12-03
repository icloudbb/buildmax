package client

import (
	"context"
	"fmt"
	"net/url"
	"time"

	coreissue "github.com/icloudbb/buildmax/internal/core/issue"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
)

// NeedsMe is one Space's answer to GET /api/spaces/{space_id}/needs-me: the
// four groups internal/service/needsme defines, each up to ten items with the
// total that matched. Only the fields a reader shows are decoded.
type NeedsMe struct {
	AttentionIssues     NeedsMeIssues   `json:"attention_issues"`
	FailedTasks         NeedsMeTasks    `json:"failed_tasks"`
	AwaitingAnswerTasks NeedsMeTasks    `json:"awaiting_answer_tasks"`
	WorkflowRequests    NeedsMeRequests `json:"workflow_requests"`
}

type NeedsMeIssues struct {
	Items []NeedsMeIssue `json:"items"`
	Total int            `json:"total"`
}

// NeedsMeIssue is an Issue the caller owns and why it needs them: run_failed,
// awaiting_answer, or workflow_request.
type NeedsMeIssue struct {
	Issue  coreissue.Issue `json:"issue"`
	Reason string          `json:"reason"`
}

type NeedsMeTasks struct {
	Items []NeedsMeTask `json:"items"`
	Total int           `json:"total"`
}

// NeedsMeTask is a run waiting on the caller, named by its origin when it has
// one, as every other reader names it.
type NeedsMeTask struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	CreatedAt    time.Time        `json:"created_at"`
	EndedAt      *time.Time       `json:"ended_at"`
	ErrorMessage *string          `json:"error_message"`
	Origin       *coretask.Origin `json:"origin"`
}

type NeedsMeRequests struct {
	Items []NeedsMeRequest `json:"items"`
	Total int              `json:"total"`
}

// NeedsMeRequest is a pending Workflow request: a human_input step's prompt,
// or the questions a step's Agent asked.
type NeedsMeRequest struct {
	ID            string                 `json:"id"`
	WorkflowRunID string                 `json:"workflow_run_id"`
	NodeID        string                 `json:"node_id"`
	Kind          string                 `json:"kind"`
	Prompt        string                 `json:"prompt"`
	Questions     []NeedsMeRequestPrompt `json:"questions"`
	CreatedAt     time.Time              `json:"created_at"`
}

// NeedsMeRequestPrompt is the part of an asked question a summary needs.
type NeedsMeRequestPrompt struct {
	Question string `json:"question"`
}

// SpaceNeedsMe is one Space's groups, with the Space they belong to.
type SpaceNeedsMe struct {
	SpaceID   string
	SpaceName string
	NeedsMe   NeedsMe
}

// ListNeedsMe asks every Space the caller belongs to what waits on them. As
// with ListOwnedIssues, a Space that fails is reported and skipped, so one
// unreadable Space never hides the others' work.
func (c *Client) ListNeedsMe(ctx context.Context, token string) ([]SpaceNeedsMe, []error) {
	spaces, err := c.ListSpaces(ctx, token)
	if err != nil {
		return nil, []error{fmt.Errorf("list spaces: %w", err)}
	}
	var out []SpaceNeedsMe
	var problems []error
	for _, space := range spaces {
		var needs NeedsMe
		if err := c.getJSON(ctx, token, "/api/spaces/"+url.PathEscape(space.ID)+"/needs-me", &needs); err != nil {
			problems = append(problems, fmt.Errorf("space %s: %w", space.Name, err))
			continue
		}
		out = append(out, SpaceNeedsMe{SpaceID: space.ID, SpaceName: space.Name, NeedsMe: needs})
	}
	return out, problems
}
