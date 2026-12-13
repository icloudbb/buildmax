// Package runterminal announces a task run that reached a terminal status.
package runterminal

import (
	"context"
	"log/slog"

	coretask "github.com/icloudbb/buildmax/internal/core/task"
	"github.com/icloudbb/buildmax/internal/server/websocket"
)

// Announcer closes out a run: it tells the stream hub the task is done and
// hands the outcome to whoever the server wired up.
type Announcer struct {
	Runs coretask.RunStore
	Hub  websocket.StreamHub
	// On receives the outcome. Nil means nobody is listening beyond the hub.
	On func(ctx context.Context, info coretask.RunTerminalInfo)
	// Group owns the callback goroutines so a shutdown can wait for them. Nil
	// spawns them unowned, which is what a test that never stops has.
	Group *Group
}

// Every terminal outcome goes through here — reported by a worker or written by
// the server on a cancel — because a conversation that started a task waits for
// exactly one of these. Losing it leaves the conversation waiting for a run that
// has already stopped.
// Announce tells everyone watching that a run finished.
//
// Two things trigger it: a worker reporting its own outcome, and a user
// cancelling from the Portal. Both must reach the same listeners in the same
// order, so it is one mechanism rather than a copy on each path.
func (a *Announcer) Announce(ctx context.Context, taskRunID, status string, output, errorMessage *string) {
	run, task, _ := a.Runs.GetTaskRunWithTask(ctx, taskRunID)
	if run == nil {
		return
	}
	a.Hub.Done(run.ID)
	if task == nil || a.handedOff(ctx, run, task) {
		return
	}
	info := coretask.RunTerminalInfo{
		TaskRunID:      run.ID,
		TaskID:         run.TaskID,
		ConversationID: task.ConversationID,
		SpaceID:        task.SpaceID,
		UserID:         task.CreatedBy,
		Status:         status,
		Output:         output,
		Structured:     run.Structured,
		ErrorMessage:   errorMessage,
		AwaitingAnswer: len(run.Questions) > 0,
	}
	a.Group.Go(func() {
		slog.Default().Info("firing task run terminal callbacks", "task_run_id", info.TaskRunID, "status", info.Status)
		if a.On != nil {
			a.On(context.Background(), info)
		}
	})
}

// handedOff reports whether run ended by handing off to a successor that
// continues the same objective. Its listeners hear the successor's outcome
// instead, so an Issue, a chat, or an Assistant is told once, at the end. A
// handoff whose successor was never started is announced like any run. See
// docs/design/plugin-space-distribution.md §16.1.
func (a *Announcer) handedOff(ctx context.Context, run *coretask.Run, task *coretask.Task) bool {
	if !run.PluginHandoff || task.LastRunID == nil || *task.LastRunID == run.ID {
		return false
	}
	next, err := a.Runs.GetTaskRun(ctx, *task.LastRunID)
	return err == nil && coretask.HandsOffTo(run, next)
}
