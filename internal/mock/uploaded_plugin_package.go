package mock

import (
	"context"
	"sync"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// MockUploadedPluginPackageStore records uploaded packages by digest.
type MockUploadedPluginPackageStore struct {
	mu       sync.Mutex
	Packages map[string]coreplugin.UploadedPackage
	// Puts counts the records actually created, so a test can tell a reused
	// digest from a second write.
	Puts int
}

func NewMockUploadedPluginPackageStore() *MockUploadedPluginPackageStore {
	return &MockUploadedPluginPackageStore{Packages: map[string]coreplugin.UploadedPackage{}}
}

func (m *MockUploadedPluginPackageStore) PutUploadedPluginPackage(_ context.Context, pkg coreplugin.UploadedPackage) (*coreplugin.UploadedPackage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if got, ok := m.Packages[pkg.Digest]; ok {
		return &got, nil
	}
	m.Packages[pkg.Digest] = pkg
	m.Puts++
	return &pkg, nil
}

func (m *MockUploadedPluginPackageStore) GetUploadedPluginPackage(_ context.Context, digest string) (*coreplugin.UploadedPackage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	got, ok := m.Packages[digest]
	if !ok {
		return nil, apierr.ErrNotFound
	}
	return &got, nil
}
