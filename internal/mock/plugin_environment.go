package mock

import (
	"context"
	"sync"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// MockPluginEnvironmentStore holds what runs staged for their Tasks and the
// revisions later runs are based on.
type MockPluginEnvironmentStore struct {
	mu           sync.Mutex
	Staged       map[string][]coreplugin.EnvironmentEntry
	Environments map[string]*coreplugin.PluginEnvironment
	// Handoff records the runs that asked for an immediate handoff.
	Handoff map[string]bool
	// StageErr, when set, is what staging returns: a run that is no longer
	// executing, say.
	StageErr error
}

func NewMockPluginEnvironmentStore() *MockPluginEnvironmentStore {
	return &MockPluginEnvironmentStore{
		Staged:       map[string][]coreplugin.EnvironmentEntry{},
		Environments: map[string]*coreplugin.PluginEnvironment{},
		Handoff:      map[string]bool{},
	}
}

func (m *MockPluginEnvironmentStore) StageTaskRunPluginEntry(_ context.Context, taskRunID string, entry coreplugin.EnvironmentEntry, handoff bool) (*coreplugin.EnvironmentEntry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.StageErr != nil {
		return nil, false, m.StageErr
	}
	if handoff {
		m.Handoff[taskRunID] = true
	}
	for _, e := range m.Staged[taskRunID] {
		if e.PluginName == entry.PluginName {
			out := e
			return &out, false, nil
		}
	}
	m.Staged[taskRunID] = append(m.Staged[taskRunID], entry)
	return &entry, true, nil
}

func (m *MockPluginEnvironmentStore) GetPluginEnvironment(_ context.Context, publicID string) (*coreplugin.PluginEnvironment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	env, ok := m.Environments[publicID]
	if !ok {
		return nil, apierr.ErrNotFound
	}
	out := *env
	return &out, nil
}
