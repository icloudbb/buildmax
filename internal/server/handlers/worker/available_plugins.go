package worker

import (
	"errors"
	"net/http"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
	"github.com/icloudbb/buildmax/internal/server/httputil"
	pluginsvc "github.com/icloudbb/buildmax/internal/service/plugin"
)

// A run may read its own space's activation ceiling — what that space lets its
// runs use, and what each release contributes — so an Agent that lacks a
// capability can find one before anything is installed. The space comes from
// the run, never the request, and the read changes nothing: it is the same
// ceiling a member reads on the space route, not the deployment catalog, which
// stays user-scoped. See docs/design/plugin-space-distribution.md §16.

func (h *Handler) searchAvailablePlugins(w http.ResponseWriter, r *http.Request) {
	spaceID, ok := h.runSpace(w, r, "search_available_plugins")
	if !ok {
		return
	}
	result, err := h.cfg.Plugins.Search(r.Context(), spaceID, r.URL.Query().Get(pluginwire.QuerySearch))
	if err != nil {
		httputil.WriteInternalError(w, err, "worker handler error", "handler", "search_available_plugins", "task_run_id", r.PathValue("task_run_id"))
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

func (h *Handler) getAvailablePlugin(w http.ResponseWriter, r *http.Request) {
	name, ok := httputil.PathValue(w, r, "plugin_name")
	if !ok {
		return
	}
	spaceID, ok := h.runSpace(w, r, "get_available_plugin")
	if !ok {
		return
	}
	got, err := h.cfg.Plugins.AvailableNamed(r.Context(), spaceID, name)
	switch {
	case err == nil:
		httputil.WriteJSON(w, http.StatusOK, pluginwire.NewAvailablePlugin(got.Plugin, got.Release, got.Activated))
	case errors.Is(err, apierr.ErrNotFound):
		httputil.WriteJSONError(w, http.StatusNotFound, "no plugin named "+name+" is in the catalog")
	case errors.Is(err, pluginsvc.ErrNotActivated),
		errors.Is(err, pluginsvc.ErrActivationSuspended),
		errors.Is(err, pluginsvc.ErrExecutableContent),
		errors.Is(err, pluginsvc.ErrNoActivatableRelease):
		httputil.WriteJSONError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		httputil.WriteInternalError(w, err, "worker handler error", "handler", "get_available_plugin", "task_run_id", r.PathValue("task_run_id"))
	}
}

// runSpace resolves the space of the executing run the path names.
func (h *Handler) runSpace(w http.ResponseWriter, r *http.Request, handler string) (string, bool) {
	if h.cfg.Plugins == nil || h.cfg.Plugins.Activations == nil || h.cfg.Plugins.Spaces == nil || h.cfg.TaskRuns == nil {
		httputil.WriteJSONError(w, http.StatusServiceUnavailable, "plugin activation is not configured")
		return "", false
	}
	taskRunID := r.PathValue("task_run_id")
	run, task, err := h.cfg.TaskRuns.GetTaskRunWithTask(r.Context(), taskRunID)
	if err != nil {
		httputil.WriteInternalError(w, err, "worker handler error", "handler", handler, "task_run_id", taskRunID)
		return "", false
	}
	if run == nil || task == nil {
		httputil.WriteJSONError(w, http.StatusNotFound, "run not found")
		return "", false
	}
	if !requireRunning(w, run.Status) {
		return "", false
	}
	return task.SpaceID, true
}

// addTaskPlugin stages a plugin from the run's own space's ceiling for the
// run's Task. The run keeps what it loaded; the Task's next run gets the
// addition once this one succeeds. The space's acquisition policy decides
// whether a run may ask at all.
func (h *Handler) addTaskPlugin(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Plugins == nil || h.cfg.Plugins.Environments == nil || h.cfg.TaskRuns == nil {
		httputil.WriteJSONError(w, http.StatusServiceUnavailable, "plugin acquisition is not configured")
		return
	}
	var req pluginwire.AddTaskPluginRequest
	if !httputil.DecodeJSONBody(w, r, &req) {
		return
	}
	if req.PluginName == "" {
		httputil.WriteJSONError(w, http.StatusBadRequest, "plugin_name is required")
		return
	}
	taskRunID := r.PathValue("task_run_id")
	run, task, err := h.cfg.TaskRuns.GetTaskRunWithTask(r.Context(), taskRunID)
	if err != nil {
		httputil.WriteInternalError(w, err, "worker handler error", "handler", "add_task_plugin", "task_run_id", taskRunID)
		return
	}
	if run == nil || task == nil {
		httputil.WriteJSONError(w, http.StatusNotFound, "run not found")
		return
	}
	if !requireRunning(w, run.Status) {
		return
	}
	got, err := h.cfg.Plugins.AddToTask(r.Context(), pluginsvc.AddToTaskInput{
		SpaceID:      task.SpaceID,
		TaskRunID:    run.ID,
		PluginName:   req.PluginName,
		PrincipalID:  task.CreatedBy,
		Loaded:       run.PluginPins,
		Handoff:      req.Handoff,
		WorkflowStep: task.IsWorkflowStep(),
	})
	writeAddResult(w, r, got, err, "no plugin named "+req.PluginName+" is in the catalog")
}

// addTaskPluginUpload adds a package the run uploads — one from a private
// source or one the Agent built — to the run's Task. The body is the package
// archive. Only a space whose acquisition policy is `any` accepts one.
func (h *Handler) addTaskPluginUpload(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Plugins == nil || h.cfg.Plugins.Environments == nil || h.cfg.Plugins.Uploads == nil || h.cfg.TaskRuns == nil {
		httputil.WriteJSONError(w, http.StatusServiceUnavailable, "uploaded plugin packages are not configured")
		return
	}
	taskRunID := r.PathValue("task_run_id")
	run, task, err := h.cfg.TaskRuns.GetTaskRunWithTask(r.Context(), taskRunID)
	if err != nil {
		httputil.WriteInternalError(w, err, "worker handler error", "handler", "add_task_plugin_upload", "task_run_id", taskRunID)
		return
	}
	if run == nil || task == nil {
		httputil.WriteJSONError(w, http.StatusNotFound, "run not found")
		return
	}
	if !requireRunning(w, run.Status) {
		return
	}
	got, err := h.cfg.Plugins.AddUploadToTask(r.Context(), pluginsvc.AddUploadInput{
		SpaceID:      task.SpaceID,
		TaskRunID:    run.ID,
		Body:         r.Body,
		PrincipalID:  task.CreatedBy,
		Loaded:       run.PluginPins,
		Handoff:      r.URL.Query().Get(pluginwire.QueryHandoff) == "true",
		WorkflowStep: task.IsWorkflowStep(),
	})
	writeAddResult(w, r, got, err, "run not found")
}

// writeAddResult answers both ways of adding a plugin to a Task.
func writeAddResult(w http.ResponseWriter, r *http.Request, got *pluginsvc.AddToTaskResult, err error, notFound string) {
	switch {
	case err == nil:
		httputil.WriteJSON(w, http.StatusOK, pluginwire.AddTaskPluginResponse{
			Outcome:   string(got.Outcome),
			Name:      got.Entry.PluginName,
			Version:   got.Entry.Version,
			Digest:    got.Entry.Digest,
			Activated: got.Activated,
			Handoff:   got.Handoff,
		})
	case errors.Is(err, pluginsvc.ErrAcquisitionOff), errors.Is(err, pluginsvc.ErrUploadsNotAllowed):
		httputil.WriteJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, pluginsvc.ErrHandoffInWorkflowStep), errors.Is(err, pluginsvc.ErrUploadNameTaken):
		httputil.WriteJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, apierr.ErrNotFound):
		httputil.WriteJSONError(w, http.StatusNotFound, notFound)
	case errors.Is(err, pluginsvc.ErrNotActivated),
		errors.Is(err, pluginsvc.ErrActivationSuspended),
		errors.Is(err, pluginsvc.ErrExecutableContent),
		errors.Is(err, pluginsvc.ErrNoActivatableRelease),
		errors.Is(err, pluginsvc.ErrInvalidPackage):
		httputil.WriteJSONError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		httputil.WriteInternalError(w, err, "worker handler error", "handler", "add_task_plugin", "task_run_id", r.PathValue("task_run_id"))
	}
}
