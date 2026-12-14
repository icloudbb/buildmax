package agentapp

import (
	"context"
	"errors"

	"github.com/icloudbb/buildmax/internal/core/agent"
	"github.com/icloudbb/buildmax/internal/infra/runrelay"
	"github.com/icloudbb/buildmax/internal/infra/trace"
	"github.com/icloudbb/buildmax/internal/util/secretscan"
)

// relayMaxField bounds each relayed text field. A device shows a summary of a
// tool call or a prompt, not the whole of it, so this is tighter than the
// trace's own bound.
const relayMaxField = 2048

// relayTurnStart is the event that opens a turn on a watching device: the
// prompt, or the title of the background event the turn answers.
func (a *AgentApp) relayTurnStart(prompt string, event *BackgroundEvent) runrelay.Event {
	ev := runrelay.Event{Type: runrelay.EventTurnStart}
	if event != nil {
		ev.Source = event.Source
		ev.Content = trace.BoundRedacted(event.Title, relayMaxField, a.secretRedactor)
		return ev
	}
	ev.Content = trace.BoundRedacted(prompt, relayMaxField, a.secretRedactor)
	return ev
}

// relayTurnEnd reports how the turn ended. A cancelled context is a stop, not a
// failure, whether or not the loop surfaced it as an error.
func (a *AgentApp) relayTurnEnd(ctx context.Context, err error) runrelay.Event {
	ev := runrelay.Event{Type: runrelay.EventTurnEnd, Status: runrelay.TurnSucceeded}
	switch {
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		ev.Status = runrelay.TurnCanceled
	case err != nil:
		ev.Status = runrelay.TurnFailed
		ev.Error = trace.BoundRedacted(err.Error(), relayMaxField, a.secretRedactor)
	}
	return ev
}

// relayEventSink tees the run events a device needs to follow a turn — tool
// calls and messages added mid-turn — to the Remote Control relay, then passes
// every event on to the caller's sink.
func (a *AgentApp) relayEventSink(caller func(agent.Event)) func(agent.Event) {
	if a == nil || a.remoteRelay == nil {
		return caller
	}
	relay, red := a.remoteRelay, a.secretRedactor
	return func(e agent.Event) {
		if ev, ok := relayEvent(e, red); ok {
			relay.SendEvent(ev)
		}
		if caller != nil {
			caller(e)
		}
	}
}

// relayEvent maps a runtime event to the relayed shape through the trace record,
// which redacts and bounds it. A tool's result stays on the machine: the device
// shows that a call ran and how it ended, not its output.
func relayEvent(e agent.Event, red *secretscan.Redactor) (runrelay.Event, bool) {
	switch e.Kind {
	case agent.EventToolStart, agent.EventToolEnd, agent.EventToolDenied, agent.EventUserInput:
	default:
		return runrelay.Event{}, false
	}
	rec, ok := trace.EventRecord(e, relayMaxField, red)
	if !ok {
		return runrelay.Event{}, false
	}
	return runrelay.Event{
		Type:       rec.Type,
		Content:    rec.Content,
		Tool:       rec.Tool,
		ToolCallID: rec.ToolCallID,
		Args:       rec.Args,
		DurationMS: rec.DurationMS,
		ErrorKind:  rec.ErrorKind,
		DenyReason: rec.DenyReason,
	}, true
}
