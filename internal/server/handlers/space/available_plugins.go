package space

import (
	"net/http"

	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/server/httputil"
)

// The available-plugin routes read a space's activation ceiling: what its runs
// may use, and the release each would get. Like the activation list they are
// any member's to read, and they change nothing — in an open space, reading a
// plugin naming would activate does not activate it.

func (h *Handler) searchAvailablePluginsHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	result, err := h.cfg.Plugins.Search(r.Context(), spaceID, r.URL.Query().Get(pluginwire.QuerySearch))
	if err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "search_available_plugins", "user_id", userID, "space_id", spaceID)
		return
	}
	out := pluginwire.AvailablePluginsResponse{
		Curation:  result.Curation,
		Plugins:   make([]pluginwire.AvailablePlugin, 0, len(result.Plugins)),
		Matches:   result.Matches,
		Available: result.Available,
	}
	for _, p := range result.Plugins {
		out.Plugins = append(out.Plugins, pluginwire.NewAvailablePlugin(p.Plugin, p.Release, p.Activated))
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) getAvailablePluginHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	name, ok := httputil.PathValue(w, r, "plugin_name")
	if !ok {
		return
	}
	got, err := h.cfg.Plugins.AvailableNamed(r.Context(), spaceID, name)
	if err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "get_available_plugin", "user_id", userID, "space_id", spaceID, "plugin_name", name)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, pluginwire.NewAvailablePlugin(got.Plugin, got.Release, got.Activated))
}
