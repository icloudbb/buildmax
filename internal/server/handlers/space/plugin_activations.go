package space

import (
	"errors"
	corespace "github.com/icloudbb/buildmax/internal/core/space"
	"net/http"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/server/httputil"
	pluginsvc "github.com/icloudbb/buildmax/internal/service/plugin"
)

// Activation routes are space-scoped where the catalog routes are
// deployment-scoped: the catalog says what exists, an activation says what one
// space's background runs may use.
//
// Reading is any member's, because "why did this run have this plugin" is a
// question anyone debugging a run asks. Changing is ActionManageAgents, which
// is the authority a space's other shared automation already needs.

func (h *Handler) requirePluginService(w http.ResponseWriter) bool {
	if h.cfg.Plugins == nil || h.cfg.Plugins.Activations == nil {
		httputil.WriteJSONError(w, http.StatusServiceUnavailable, "plugin activation is not configured")
		return false
	}
	return true
}

// writePluginActivationError maps the refusals this package's callers can act
// on. Everything else falls through to the caller's internal-error path.
func writePluginActivationError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, pluginsvc.ErrExecutableContent),
		errors.Is(err, pluginsvc.ErrNoActivatableRelease),
		errors.Is(err, pluginsvc.ErrNotActivated),
		errors.Is(err, pluginsvc.ErrActivationSuspended),
		errors.Is(err, pluginsvc.ErrInvalidCuration),
		errors.Is(err, pluginsvc.ErrInvalidAcquisition):
		httputil.WriteJSONError(w, http.StatusUnprocessableEntity, err.Error())
		return true
	case errors.Is(err, coreplugin.ErrAlreadyActivated):
		// Already activated is a conflict rather than a failure: moving to
		// another release is the PATCH, and saying so is more use than 500.
		httputil.WriteJSONError(w, http.StatusConflict, err.Error())
		return true
	case errors.Is(err, apierr.ErrNotFound):
		httputil.WriteJSONError(w, http.StatusNotFound, "no such plugin or release")
		return true
	}
	return httputil.WriteServiceError(w, err)
}

func (h *Handler) listPluginActivationsHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	activations, err := h.cfg.Plugins.ListActivations(r.Context(), spaceID)
	if err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "list_plugin_activations", "user_id", userID, "space_id", spaceID)
		return
	}
	space, err := h.cfg.Spaces.GetSpace(r.Context(), spaceID)
	if err != nil {
		httputil.WriteInternalError(w, err, "handler error", "handler", "list_plugin_activations", "user_id", userID, "space_id", spaceID)
		return
	}
	if space == nil {
		httputil.WriteJSONError(w, http.StatusNotFound, "space not found")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, pluginwire.ActivationsResponse{
		Curation:    coreplugin.NormalizeCuration(string(space.PluginCuration)),
		Acquisition: coreplugin.NormalizeAcquisition(string(space.PluginAcquisition)),
		Activations: activations,
	})
}

func (h *Handler) activatePluginHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if _, ok := h.guard().SpaceAction(w, r, userID, spaceID, corespace.ActionManageAgents); !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	var req pluginwire.ActivateRequest
	if !httputil.DecodeJSONBody(w, r, &req) {
		return
	}
	if req.PluginName == "" {
		httputil.WriteJSONError(w, http.StatusBadRequest, "plugin_name is required")
		return
	}
	activated, err := h.cfg.Plugins.Activate(r.Context(), pluginsvc.ActivateInput{
		SpaceID:    spaceID,
		PluginName: req.PluginName,
		Version:    req.Version,
		ActorID:    userID,
	})
	if err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "activate_plugin", "user_id", userID, "space_id", spaceID)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, activated)
}

func (h *Handler) patchPluginActivationHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if _, ok := h.guard().SpaceAction(w, r, userID, spaceID, corespace.ActionManageAgents); !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	pluginName, ok := httputil.PathValue(w, r, "plugin_name")
	if !ok {
		return
	}
	var req pluginwire.UpdateActivationRequest
	if !httputil.DecodeJSONBody(w, r, &req) {
		return
	}
	if req.Version == nil && req.Enabled == nil {
		httputil.WriteJSONError(w, http.StatusBadRequest, "name version or enabled: a request that changes neither is not a change")
		return
	}

	// The pin moves first. Suspending and repointing in one request is
	// unusual but well defined, and doing the pin first means a refused move
	// leaves the activation as it was rather than suspended-and-unmoved.
	var current *coreplugin.Activation
	if req.Version != nil {
		moved, err := h.cfg.Plugins.MovePin(r.Context(), pluginsvc.ActivateInput{
			SpaceID:    spaceID,
			PluginName: pluginName,
			Version:    *req.Version,
			ActorID:    userID,
		})
		if err != nil {
			if writePluginActivationError(w, err) {
				return
			}
			httputil.WriteInternalError(w, err, "handler error", "handler", "move_plugin_pin", "user_id", userID, "space_id", spaceID)
			return
		}
		current = moved
	}
	if req.Enabled != nil {
		updated, err := h.cfg.Plugins.SetActivationEnabled(r.Context(), spaceID, pluginName, *req.Enabled, userID)
		if err != nil {
			if writePluginActivationError(w, err) {
				return
			}
			httputil.WriteInternalError(w, err, "handler error", "handler", "set_plugin_activation_enabled", "user_id", userID, "space_id", spaceID)
			return
		}
		current = updated
	}
	httputil.WriteJSON(w, http.StatusOK, current)
}

func (h *Handler) setPluginCurationHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if _, ok := h.guard().SpaceAction(w, r, userID, spaceID, corespace.ActionManageAgents); !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	var req pluginwire.SetCurationRequest
	if !httputil.DecodeJSONBody(w, r, &req) {
		return
	}
	if err := h.cfg.Plugins.SetCuration(r.Context(), spaceID, req.Curation, userID); err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "set_plugin_curation", "user_id", userID, "space_id", spaceID)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, pluginwire.SetCurationRequest{Curation: req.Curation})
}

// setPluginAcquisitionHandler decides whether the space's runs may add a plugin
// to their own Task. It is plugin-management authority, so it takes the same
// action as curating the list.
func (h *Handler) setPluginAcquisitionHandler(w http.ResponseWriter, r *http.Request) {
	userID, spaceID, ok := h.guard().UserAndPathSpace(w, r, h.cfg.Spaces, "spaces not configured")
	if !ok {
		return
	}
	if _, ok := h.guard().SpaceAction(w, r, userID, spaceID, corespace.ActionManageAgents); !ok {
		return
	}
	if !h.requirePluginService(w) {
		return
	}
	var req pluginwire.SetAcquisitionRequest
	if !httputil.DecodeJSONBody(w, r, &req) {
		return
	}
	if err := h.cfg.Plugins.SetAcquisition(r.Context(), spaceID, req.Acquisition, userID); err != nil {
		if writePluginActivationError(w, err) {
			return
		}
		httputil.WriteInternalError(w, err, "handler error", "handler", "set_plugin_acquisition", "user_id", userID, "space_id", spaceID)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, pluginwire.SetAcquisitionRequest{Acquisition: req.Acquisition})
}
