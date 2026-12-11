package client

import (
	"context"
	"time"

	coreissue "github.com/icloudbb/buildmax/internal/core/issue"
	coretask "github.com/icloudbb/buildmax/internal/core/task"
)

// NeedsMe is GET /api/needs-me: the four groups internal/service/needsme
// defines, merged across every Space the caller belongs to, each up to ten
// items with the total that matched. Every item names its Space. Only the
// fields a reader shows are decoded.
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
	SpaceID   string          `json:"space_id"`
	SpaceName string          `json:"space_name"`
	Issue     coreissue.Issue `json:"issue"`
	Reason    string          `json:"reason"`
}

type NeedsMeTasks struct {
	Items []NeedsMeTask `json:"items"`
	Total int           `json:"total"`
}

// NeedsMeTask is a run waiting on the caller.
type NeedsMeTask struct {
	SpaceID   string     `json:"space_id"`
	SpaceName string     `json:"space_name"`
	Task      NeedsMeRun `json:"task"`
}

// NeedsMeRun is the part of a Task a reader shows, named by its origin when
// it has one, as every other reader names it.
type NeedsMeRun struct {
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

// NeedsMeRequest is a pending Workflow request in a Space.
type NeedsMeRequest struct {
	SpaceID   string              `json:"space_id"`
	SpaceName string              `json:"space_name"`
	Request   NeedsMeRequestFacts `json:"request"`
}

// NeedsMeRequestFacts is the part of a request a reader shows: a human_input
// step's prompt, or the questions a step's Agent asked.
type NeedsMeRequestFacts struct {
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

// ListNeedsMe asks the server what waits on the caller in every Space they
// belong to. The server merges and bounds the Spaces, so this is one read.
func (c *Client) ListNeedsMe(ctx context.Context, token string) (*NeedsMe, error) {
	var needs NeedsMe
	if err := c.getJSON(ctx, token, "/api/needs-me", &needs); err != nil {
		return nil, err
	}
	return &needs, nil
}
