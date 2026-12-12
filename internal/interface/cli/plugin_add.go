package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/icloudbb/buildmax/internal/infra/httpclient"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/infra/workerclient"

	"github.com/spf13/cobra"
)

// `plugin add` is how a running Agent acquires a capability its selection
// lacks: it adds a plugin from the space's activation ceiling to the run's own
// Task. It never changes the running process — tools, prompt layers, and
// hooks were fixed when the run started — so the addition reaches the Task's
// next run, once this one succeeds. It is not `plugin install`, which writes
// into this machine's BUILDMAX_HOME. See
// docs/design/plugin-space-distribution.md §16.

func newPluginAddCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "add <name>",
		Short: "Add a plugin your space allows to this run's Task, for its next run",
		Long: "Adds a plugin from this run's space's activation ceiling to the run's\n" +
			"Task. This run keeps the plugins it started with; when it succeeds, the\n" +
			"Task's next run (a Continue) loads the plugin at the release shown.\n" +
			"The space must allow running agents to add plugins, which a space\n" +
			"admin sets in Portal. Run `buildmax plugin search` to find one.\n\n" +
			"It works only inside a worker run.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wb := inWorkerRun()
			if wb == nil {
				return fmt.Errorf("`buildmax plugin add` adds a plugin to a running Task and works only inside a worker run; " +
					"to give an agent a plugin, add it to the agent's plugins in Portal")
			}
			got, err := workerclient.AddTaskPlugin(cmd.Context(), wb.cfg, wb.taskRunID, args[0])
			if err != nil {
				return addPluginError(args[0], err)
			}
			writeAddedPlugin(cmd.OutOrStdout(), *got)
			return nil
		},
	}
}

func writeAddedPlugin(w io.Writer, got pluginwire.AddTaskPluginResponse) {
	release := got.Name + " " + got.Version
	switch got.Outcome {
	case "already_loaded":
		fmt.Fprintf(w, "%s is already loaded in this run; nothing was added. Use its skills and subagents now.\n", release)
		return
	case "already_staged":
		fmt.Fprintf(w, "%s was already added to this Task; nothing changed.\n", release)
	default:
		fmt.Fprintf(w, "Added %s to this Task.\n", release)
	}
	if got.Activated {
		fmt.Fprintln(w, "This also activated it in the space, so agents in the space can now name it.")
	}
	fmt.Fprintln(w, "This run cannot use it: its tools and skills were fixed when it started. "+
		"If this run succeeds, the Task's next run loads it. Finish what you can now, "+
		"and say in your answer that continuing the Task will have the plugin.")
}

func addPluginError(name string, err error) error {
	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusForbidden:
			return fmt.Errorf("cannot add plugin %q: %s", name, httpErr.Message)
		case http.StatusConflict:
			return fmt.Errorf("cannot add plugin %q: this run is no longer executing", name)
		}
	}
	return unavailablePluginError(name, "this run's space", err)
}
