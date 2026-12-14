# Remote Control

Remote Control lets you start an agent session at your desk and keep working with
it from another device — a laptop or a phone browser — through your BuildMax
server. The session keeps running on your machine: your files, tools, and MCP
servers stay local, and the other device is just a window onto it.

## Start a reachable session

Sign in first, then start an interactive session with Remote Control on:

```bash
buildmax --remote-control
buildmax --remote-control --remote-control-name "My project"
```

The session connects to the managed server it is signed in to and registers
itself under your account. When it is reachable, the log prints the session it
was assigned. `--remote-control-name` sets the label another device shows; it
defaults to your machine's host name.

Remote Control needs a login (`buildmax login`); it has nothing to reach without
a managed server. It is off unless you pass the flag.

## Watch and steer from another device

Open **Remote Control** in Portal on the other device. You will see your live
sessions, each with an online dot. Open one to:

- **Watch it work**, turn by turn: each turn shows the message that started it,
  the tool calls it makes as they run and finish, and the reply as it streams.
  The header says whether a turn is running or the session is idle.
- **Send a follow-up message** — it is delivered into the running turn, or starts
  a new one if the session is idle, exactly as if you had typed it at the
  terminal.
- **Approve or deny a tool call** when the session asks for permission. Whoever
  answers first — the terminal or the device — wins, and the other prompt clears.
- **Answer the agent's questions** when it asks you to decide something: pick an
  option, check several, or type your own answer, one question at a time. As
  with approvals, the first answer from either side wins.
- **Stop a running turn** with the Stop button, shown only while a turn is
  running. It interrupts that turn; the session stays usable.

At the terminal, a message or Stop that came from another device is marked
`⇄` in the transcript, so you can tell it from your own typing.

## What stays on your machine

Execution, the filesystem, and tools never leave your computer. The server
relays messages and the session's output; it is the bridge, not the runtime. A
tool call is relayed by name and arguments, never its result, and relayed text
is redacted and shortened the way the session's run trace is.
Because the server is your own BuildMax deployment, that relayed traffic stays on
infrastructure you control.

## Interruptions

If your network drops briefly, the session reconnects on its own and reattaches
to the same session, so the URL another device is watching keeps working and its
stream resumes. While the session is unreachable it shows as offline; it comes
back online when it reconnects. If you close the terminal or quit the process,
the session goes offline until you start it again.

## Not yet available

Opt-in is on the CLI/TUI today. Desktop and print-mode opt-in, mobile push
notifications, and per-device trust are not built.
