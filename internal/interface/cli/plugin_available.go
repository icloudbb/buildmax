package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"text/tabwriter"

	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/infra/httpclient"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/infra/workerclient"
	"github.com/icloudbb/buildmax/internal/interface/pluginmgr"

	"github.com/spf13/cobra"
)

// `plugin search` and `plugin inspect` read a space's activation ceiling — what
// its runs may use, and what each release contributes — so an Agent that lacks
// a capability can find one before anything is installed. They are read-only,
// and they read the ceiling rather than the catalog: in a curated space a
// plugin nobody activated is not something the space's runs can have. See
// docs/design/plugin-space-distribution.md §16.

// providesWidth bounds a search row's capability summary; inspect lists it whole.
const providesWidth = 80

func newPluginSearchCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "search [terms...]",
		Short: "Search the plugins a space lets its runs use",
		Long: "Lists the plugins a space's background runs may use — the space's\n" +
			"activation ceiling, not the whole catalog — with the release each would\n" +
			"get and what it provides. Every term must appear in a plugin's name,\n" +
			"description, or skill and subagent names; with no terms it lists them\n" +
			"all. At most 20 are shown. It changes nothing.\n\n" +
			"In a local session it needs --space. Inside a worker run it takes no\n" +
			"--space: it searches the run's own space.",
		RunE: func(cmd *cobra.Command, args []string) error {
			reader, err := openAvailableReader(cmd)
			if err != nil {
				return err
			}
			query := strings.Join(args, " ")
			got, err := reader.search(cmd.Context(), query)
			if err != nil {
				return fmt.Errorf("search plugins: %w", err)
			}
			writeAvailableSearch(cmd.OutOrStdout(), *got, query, reader.where)
			return nil
		},
	}
	c.Flags().String("space", "", "the space whose plugins to search (local sessions only)")
	return c
}

func newPluginInspectCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "inspect <name>",
		Short: "Show what a plugin available to a space would add",
		Long: "Shows the release a space's runs would get for one plugin and what it\n" +
			"contributes: skills, subagents, MCP servers, hooks, and the environment\n" +
			"variables it reads. A plugin outside the space's activation ceiling is\n" +
			"refused with the reason. It changes nothing.\n\n" +
			"In a local session it needs --space. Inside a worker run it takes no\n" +
			"--space: it reads the run's own space.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reader, err := openAvailableReader(cmd)
			if err != nil {
				return err
			}
			got, err := reader.inspect(cmd.Context(), args[0])
			if err != nil {
				return unavailablePluginError(args[0], reader.where, err)
			}
			writeAvailablePlugin(cmd.OutOrStdout(), *got, reader.where)
			return nil
		},
	}
	c.Flags().String("space", "", "the space to read the plugin in (local sessions only)")
	return c
}

// availableReader reads one space's activation ceiling from wherever this
// process runs: the run's own space through the run bridge, or --space with the
// stored login.
type availableReader struct {
	search  func(ctx context.Context, query string) (*pluginwire.AvailablePluginsResponse, error)
	inspect func(ctx context.Context, name string) (*pluginwire.AvailablePlugin, error)
	// where names the space in output written for whoever reads it.
	where string
}

func openAvailableReader(cmd *cobra.Command) (*availableReader, error) {
	spaceID, _ := cmd.Flags().GetString("space")
	if wb := inWorkerRun(); wb != nil {
		if spaceID != "" {
			return nil, fmt.Errorf("inside a run, this reads the run's own space; drop --space")
		}
		return &availableReader{
			search: func(ctx context.Context, query string) (*pluginwire.AvailablePluginsResponse, error) {
				return workerclient.SearchAvailablePlugins(ctx, wb.cfg, wb.taskRunID, query)
			},
			inspect: func(ctx context.Context, name string) (*pluginwire.AvailablePlugin, error) {
				return workerclient.GetAvailablePlugin(ctx, wb.cfg, wb.taskRunID, name)
			},
			where: "this run's space",
		}, nil
	}
	if spaceID == "" {
		return nil, fmt.Errorf("--space is required: a plugin is available to a space's runs, not to a person")
	}
	session, err := pluginmgr.Open()
	if err != nil {
		return nil, err
	}
	return &availableReader{
		search: func(ctx context.Context, query string) (*pluginwire.AvailablePluginsResponse, error) {
			return session.SearchAvailable(ctx, spaceID, query)
		},
		inspect: func(ctx context.Context, name string) (*pluginwire.AvailablePlugin, error) {
			return session.InspectAvailable(ctx, spaceID, name)
		},
		where: "space " + spaceID,
	}, nil
}

func writeAvailableSearch(w io.Writer, got pluginwire.AvailablePluginsResponse, query, where string) {
	curated := coreplugin.NormalizeCuration(string(got.Curation)) == coreplugin.CurationCurated
	switch {
	case got.Available == 0 && curated:
		fmt.Fprintf(w, "No plugin is available to %s: it curates its plugins and has activated none. "+
			"A space admin activates plugins in Portal.\n", where)
		return
	case got.Available == 0:
		fmt.Fprintf(w, "No plugin is available to %s: the catalog has no plugin it could use.\n", where)
		return
	case len(got.Plugins) == 0:
		fmt.Fprintf(w, "No plugin available to %s matches %q (%s available). "+
			"Try fewer or different terms, or run `buildmax plugin search` with none to list them.\n",
			where, query, plural(got.Available, "plugin is", "plugins are"))
		return
	}

	if curated {
		fmt.Fprintf(w, "Plugins available to %s (curated: only what an admin activated).\n", where)
	} else {
		fmt.Fprintf(w, "Plugins available to %s (open: any catalog plugin, activated at the release shown the first time an agent names it).\n", where)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tVERSION\tSTATE\tPROVIDES\tDESCRIPTION")
	for _, p := range got.Plugins {
		state := "activated"
		if !p.Activated {
			state = "not activated"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", p.Name, p.Version, state, provides(p.Inspection), oneLine(p.Description))
	}
	_ = tw.Flush()
	if got.Matches > len(got.Plugins) {
		fmt.Fprintf(w, "Showing %d of %d matches; add terms to narrow the search.\n", len(got.Plugins), got.Matches)
	}
	fmt.Fprintln(w, "Run `buildmax plugin inspect <name>` to see what a plugin's release contributes.")
}

// provides summarises a release for a search row. The names are what a reader
// recognises a capability by; inspect lists the rest.
func provides(in coreplugin.Inspection) string {
	var parts []string
	if len(in.Skills) > 0 {
		parts = append(parts, plural(len(in.Skills), "skill", "skills")+": "+strings.Join(in.Skills, ", "))
	}
	if len(in.Subagents) > 0 {
		names := make([]string, 0, len(in.Subagents))
		for _, s := range in.Subagents {
			names = append(names, s.Name)
		}
		parts = append(parts, plural(len(in.Subagents), "subagent", "subagents")+": "+strings.Join(names, ", "))
	}
	if len(in.MCP) > 0 {
		parts = append(parts, plural(len(in.MCP), "MCP server", "MCP servers"))
	}
	if len(in.Hooks) > 0 {
		parts = append(parts, plural(len(in.Hooks), "hook", "hooks"))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return truncateRunes(strings.Join(parts, "; "), providesWidth)
}

func writeAvailablePlugin(w io.Writer, p pluginwire.AvailablePlugin, where string) {
	title := p.Name + " " + p.Version
	if p.DisplayName != "" && p.DisplayName != p.Name {
		title += " — " + p.DisplayName
	}
	fmt.Fprintln(w, title)
	if p.Description != "" {
		fmt.Fprintln(w, p.Description)
	}
	fmt.Fprintf(w, "Digest: %s\n", p.Digest)
	if p.Activated {
		fmt.Fprintf(w, "State: activated in %s at this release.\n", where)
	} else {
		fmt.Fprintf(w, "State: not activated yet; %s is open, so the first agent that names it activates this release.\n", where)
	}

	in := p.Inspection
	fmt.Fprintf(w, "Skills: %s\n", listOrNone(in.Skills))
	subagents := make([]string, 0, len(in.Subagents))
	for _, s := range in.Subagents {
		var detail []string
		if len(s.Tools) > 0 {
			detail = append(detail, "tools: "+strings.Join(s.Tools, ", "))
		}
		if s.Model != "" {
			detail = append(detail, "model: "+s.Model)
		}
		if len(detail) > 0 {
			subagents = append(subagents, s.Name+" ("+strings.Join(detail, "; ")+")")
		} else {
			subagents = append(subagents, s.Name)
		}
	}
	fmt.Fprintf(w, "Subagents: %s\n", listOrNone(subagents))
	mcp := make([]string, 0, len(in.MCP))
	for _, m := range in.MCP {
		target := m.Executable
		if m.Host != "" {
			target = m.Host
		}
		mcp = append(mcp, fmt.Sprintf("%s (%s %s)", m.ID, m.Transport, target))
	}
	fmt.Fprintf(w, "MCP servers: %s\n", listOrNone(mcp))
	hooks := make([]string, 0, len(in.Hooks))
	for _, h := range in.Hooks {
		hooks = append(hooks, h.Event+" "+h.Type)
	}
	fmt.Fprintf(w, "Hooks: %s\n", listOrNone(hooks))
	fmt.Fprintf(w, "Environment variables read: %s\n", listOrNone(in.EnvRefs))
	for _, warning := range in.Warnings {
		fmt.Fprintf(w, "Publisher warning: %s\n", warning)
	}
}

// unavailablePluginError says why a plugin cannot be read, in words a model can
// act on: the server's reason, and where to look instead.
func unavailablePluginError(name, where string, err error) error {
	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("no plugin named %q is in the catalog; run `buildmax plugin search` to see what %s can use", name, where)
		case http.StatusUnprocessableEntity:
			return fmt.Errorf("plugin %q is not available to %s: %s; run `buildmax plugin search` to see what it can use", name, where, httpErr.Message)
		}
	}
	return fmt.Errorf("inspect plugin %q: %w", name, err)
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}
