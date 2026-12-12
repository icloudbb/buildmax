package plugin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// SearchLimit is the most matches one search returns. A search result is read
// by a model, so the bound is on what it reads; the total still says how many
// more there are.
const SearchLimit = 20

// ErrActivationSuspended means the space activated the plugin but suspended
// it, so a run naming it fails rather than loading it.
var ErrActivationSuspended = errors.New("this space has suspended its activation of this plugin")

// AvailablePlugin is one plugin a space's runs may use, and the exact release
// they would get.
type AvailablePlugin struct {
	Plugin  coreplugin.Plugin
	Release coreplugin.Release
	// Activated is false only in an open space, for a plugin no agent has
	// named yet: naming it activates Release.
	Activated bool
}

// Availability is a space's activation ceiling: everything its runs may use.
type Availability struct {
	Curation coreplugin.Curation
	Plugins  []AvailablePlugin
}

// Available returns the space's activation ceiling, sorted by name.
//
// It is the read-only half of what ResolveSelection decides on a write. In a
// curated space that is the enabled activations, at their pins. In an open
// space it adds every catalog plugin no activation names yet but naming would
// activate, at the release naming would pin. A suspended activation is out in
// both modes, because a run naming it fails. See
// docs/design/plugin-space-distribution.md §16.
func (s *Service) Available(ctx context.Context, spaceID string) (*Availability, error) {
	curation, err := s.spaceCuration(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	activations, err := s.Activations.ListPluginActivations(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	out := &Availability{Curation: curation}
	named := make(map[string]bool, len(activations))
	for i := range activations {
		named[activations[i].PluginName] = true
		got, err := s.availableActivation(ctx, activations[i])
		if errors.Is(err, ErrActivationSuspended) || errors.Is(err, apierr.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out.Plugins = append(out.Plugins, *got)
	}
	if curation == coreplugin.CurationOpen {
		entries, err := s.Catalog.ListPlugins(ctx, false)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if named[entry.Name] {
				continue
			}
			release, err := s.activatableRelease(ctx, entry.Name, "")
			if errors.Is(err, ErrExecutableContent) || errors.Is(err, ErrNoActivatableRelease) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out.Plugins = append(out.Plugins, AvailablePlugin{Plugin: entry, Release: *release})
		}
	}
	slices.SortFunc(out.Plugins, func(a, b AvailablePlugin) int { return strings.Compare(a.Plugin.Name, b.Plugin.Name) })
	return out, nil
}

// AvailableNamed returns one plugin of the space's activation ceiling. A plugin
// outside it is an error that says why: not in the catalog
// (apierr.ErrNotFound), not activated in a curated space, suspended, or with no
// release an open space could be pinned to.
func (s *Service) AvailableNamed(ctx context.Context, spaceID, name string) (*AvailablePlugin, error) {
	curation, err := s.spaceCuration(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	activation, err := s.Activations.GetPluginActivation(ctx, spaceID, name)
	if err != nil {
		return nil, err
	}
	if activation != nil {
		return s.availableActivation(ctx, *activation)
	}
	entry, err := s.Catalog.GetPlugin(ctx, name)
	if err != nil {
		return nil, err
	}
	if entry == nil || entry.Archived() {
		return nil, apierr.ErrNotFound
	}
	if curation == coreplugin.CurationCurated {
		return nil, fmt.Errorf("%w: %s", ErrNotActivated, name)
	}
	release, err := s.activatableRelease(ctx, name, "")
	if err != nil {
		return nil, err
	}
	return &AvailablePlugin{Plugin: *entry, Release: *release}, nil
}

// availableActivation is an activation as the ceiling holds it: the pinned
// release, unless the activation is suspended. An archived entry stays in,
// because archiving leaves an existing pin working.
func (s *Service) availableActivation(ctx context.Context, a coreplugin.Activation) (*AvailablePlugin, error) {
	if !a.Enabled {
		return nil, fmt.Errorf("%w: %s", ErrActivationSuspended, a.PluginName)
	}
	entry, err := s.Catalog.GetPlugin(ctx, a.PluginName)
	if err != nil {
		return nil, err
	}
	release, err := s.Catalog.GetPluginRelease(ctx, a.PluginName, a.Version)
	if err != nil {
		return nil, err
	}
	if entry == nil || release == nil {
		return nil, apierr.ErrNotFound
	}
	return &AvailablePlugin{Plugin: *entry, Release: *release, Activated: true}, nil
}

func (s *Service) spaceCuration(ctx context.Context, spaceID string) (coreplugin.Curation, error) {
	space, err := s.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return "", err
	}
	if space == nil {
		return "", apierr.ErrNotFound
	}
	return coreplugin.NormalizeCuration(string(space.PluginCuration)), nil
}

// SearchResult is one bounded page of a search over the activation ceiling.
type SearchResult struct {
	Curation coreplugin.Curation
	// Plugins is at most SearchLimit of the matches, sorted by name.
	Plugins []AvailablePlugin
	// Matches counts every match; Available counts the whole ceiling, so a
	// miss can say whether the query or the space is what came up empty.
	Matches   int
	Available int
}

// Search returns the plugins of the space's activation ceiling that match
// query. Every whitespace-separated term must occur, ignoring case, in the
// plugin's name, display name, description, or the names of the skills and
// subagents its release contributes — those names are how a model looking for a
// capability recognises one. An empty query matches everything.
func (s *Service) Search(ctx context.Context, spaceID, query string) (*SearchResult, error) {
	all, err := s.Available(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	terms := strings.Fields(strings.ToLower(query))
	out := &SearchResult{Curation: all.Curation, Available: len(all.Plugins)}
	for _, p := range all.Plugins {
		if !matchesAll(searchText(p), terms) {
			continue
		}
		out.Matches++
		if len(out.Plugins) < SearchLimit {
			out.Plugins = append(out.Plugins, p)
		}
	}
	return out, nil
}

func searchText(p AvailablePlugin) string {
	parts := []string{p.Plugin.Name, p.Plugin.DisplayName, p.Plugin.Description}
	parts = append(parts, p.Release.Inspection.Skills...)
	for _, sub := range p.Release.Inspection.Subagents {
		parts = append(parts, sub.Name)
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

func matchesAll(text string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}
