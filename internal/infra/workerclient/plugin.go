package workerclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/icloudbb/buildmax/internal/infra/httpclient"
	"github.com/icloudbb/buildmax/internal/infra/pluginwire"
)

// SearchAvailablePlugins searches the plugins the run's own space lets its runs
// use. The space is the run's; the route takes no other.
func SearchAvailablePlugins(ctx context.Context, cfg WorkerAPIClientConfig, taskRunID, query string) (*pluginwire.AvailablePluginsResponse, error) {
	path := fmt.Sprintf(pluginwire.WorkerAvailablePath, url.PathEscape(taskRunID))
	if query != "" {
		path += "?" + url.Values{pluginwire.QuerySearch: {query}}.Encode()
	}
	var out pluginwire.AvailablePluginsResponse
	if err := getWorkerJSON(ctx, cfg, path, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetAvailablePlugin reads one plugin of the run's space's activation ceiling.
func GetAvailablePlugin(ctx context.Context, cfg WorkerAPIClientConfig, taskRunID, name string) (*pluginwire.AvailablePlugin, error) {
	path := fmt.Sprintf(pluginwire.WorkerAvailablePluginPath, url.PathEscape(taskRunID), url.PathEscape(name))
	var out pluginwire.AvailablePlugin
	if err := getWorkerJSON(ctx, cfg, path, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func getWorkerJSON(ctx context.Context, cfg WorkerAPIClientConfig, path string, dst any) error {
	resp, err := workerDo(ctx, cfg, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return httpclient.DecodeError(resp, "")
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}
