- `buildmax plugin add --handoff` lets an Agent in a worker run continue with
  the plugin it just added: when the run succeeds, the server starts the Task's
  next run itself with the plugin loaded, and the Issue, chat, or Space
  Assistant that started the work hears only the final result.
