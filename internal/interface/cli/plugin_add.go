package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/infra/httpclient"
	archive "github.com/icloudbb/buildmax/internal/infra/pluginarchive"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/infra/workerclient"

	"github.com/spf13/cobra"
)

// `plugin add` is how a running Agent acquires a capability its selection
// lacks: it adds a plugin from the space's activation ceiling to the run's own
// Task. It never changes the running process — tools, prompt layers, and
// hooks were fixed when the run started — so the addition reaches the Task's
// next run, once this one succeeds. With --handoff that next run is a
// successor the Server starts as soon as this one ends, so the objective
// continues with the plugin without waiting for a person. It is not
// `plugin install`, which writes into this machine's BUILDMAX_HOME. See
// docs/design/plugin-space-distribution.md §16.

func newPluginAddCommand() *cobra.Command {
	var handoff bool
	var pkgPath string
	cmd := &cobra.Command{
		Use:   "add <name> | add --path <dir-or-archive>",
		Short: "Add a plugin your space allows to this run's Task, for its next run",
		Long: "Adds a plugin from this run's space's activation ceiling to the run's\n" +
			"Task. This run keeps the plugins it started with; when it succeeds, the\n" +
			"Task's next run loads the plugin at the release shown. Without\n" +
			"--handoff that is the next Continue; with --handoff the server starts\n" +
			"that run as soon as this one ends, to carry on with the plugin.\n" +
			"The space must allow running agents to add plugins, which a space\n" +
			"admin sets in Portal. Run `buildmax plugin search` to find one.\n\n" +
			"With --path it adds a package of your own instead: a plugin directory\n" +
			"(one with " + coreplugin.ManifestFile + ") or a packed .tar.gz, such as one\n" +
			"from a private source or one you built. The manifest needs a name no\n" +
			"catalog plugin uses, and a version. This needs a space that allows\n" +
			"uploaded packages, and the package must not contribute hooks or MCP\n" +
			"servers.\n\n" +
			"It works only inside a worker run.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if (len(args) == 1) == (pkgPath != "") {
				return fmt.Errorf("give either a plugin name from `buildmax plugin search` or --path to a package of your own")
			}
			wb := inWorkerRun()
			if wb == nil {
				return fmt.Errorf("`buildmax plugin add` adds a plugin to a running Task and works only inside a worker run; " +
					"to give an agent a plugin, add it to the agent's plugins in Portal")
			}
			if pkgPath != "" {
				got, err := addUploadedPackage(cmd.Context(), wb, pkgPath, handoff)
				if err != nil {
					return addUploadError(pkgPath, err)
				}
				writeAddedPlugin(cmd.OutOrStdout(), *got)
				return nil
			}
			got, err := workerclient.AddTaskPlugin(cmd.Context(), wb.cfg, wb.taskRunID, args[0], handoff)
			if err != nil {
				return addPluginError(args[0], err)
			}
			writeAddedPlugin(cmd.OutOrStdout(), *got)
			return nil
		},
	}
	cmd.Flags().BoolVar(&handoff, "handoff", false,
		"continue in a successor run that loads the plugin as soon as this run ends")
	cmd.Flags().StringVar(&pkgPath, "path", "",
		"add a package of your own: a plugin directory or a packed .tar.gz")
	return cmd
}

// addUploadedPackage uploads a directory, packed here the way `plugin publish`
// packs one, or an archive as it is. The server repeats every check, so
// packing here is only the transport.
func addUploadedPackage(ctx context.Context, wb *workerBridge, pkgPath string, handoff bool) (*pluginwire.AddTaskPluginResponse, error) {
	info, err := os.Stat(pkgPath)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		f, err := os.Open(pkgPath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return workerclient.AddTaskPluginUpload(ctx, wb.cfg, wb.taskRunID, f, handoff)
	}
	var buf bytes.Buffer
	if _, err := archive.Pack(&buf, os.DirFS(pkgPath), archive.Limits{}); err != nil {
		return nil, fmt.Errorf("pack %s: %w", pkgPath, err)
	}
	return workerclient.AddTaskPluginUpload(ctx, wb.cfg, wb.taskRunID, &buf, handoff)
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
	if got.Handoff {
		fmt.Fprintln(w, "This run cannot use it: its tools and skills were fixed when it started. "+
			"End your turn now with a short note of what you were about to do with it. "+
			"When this run ends successfully, a successor run that loads the plugin "+
			"continues the objective from here.")
		return
	}
	fmt.Fprintln(w, "This run cannot use it: its tools and skills were fixed when it started. "+
		"If this run succeeds, the Task's next run loads it. Finish what you can now, "+
		"and say in your answer that continuing the Task will have the plugin. "+
		"To continue with it right away instead, run this again with --handoff and end your turn.")
}

func addPluginError(name string, err error) error {
	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusForbidden:
			return fmt.Errorf("cannot add plugin %q: %s", name, httpErr.Message)
		case http.StatusConflict:
			// Either this run has ended, or it is a Workflow step's run asking
			// to hand off; the server's message says which.
			return fmt.Errorf("cannot add plugin %q: %s", name, httpErr.Message)
		}
	}
	return unavailablePluginError(name, "this run's space", err)
}

func addUploadError(pkgPath string, err error) error {
	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
			return fmt.Errorf("cannot add the package at %s: %s", pkgPath, httpErr.Message)
		}
	}
	return fmt.Errorf("add the package at %s: %w", pkgPath, err)
}
