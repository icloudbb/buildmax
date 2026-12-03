package mock

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	coreartifact "github.com/icloudbb/buildmax/internal/core/artifact"
)

// MockArtifactStore is an in-memory coreartifact.Store for tests.
type MockArtifactStore struct {
	mu    sync.Mutex
	items []coreartifact.Artifact
	// CreateErr, when set, fails every create — the case where content is
	// already durable and the record is not.
	CreateErr error
	// shares answers ListQuery.SharedAt; NewMockArtifactShareStore sets it.
	shares *MockArtifactShareStore
}

func (m *MockArtifactStore) CreateArtifact(_ context.Context, in coreartifact.CreateInput) (*coreartifact.Artifact, error) {
	if m.CreateErr != nil {
		return nil, m.CreateErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := coreartifact.Artifact{
		ID:            in.ArtifactID,
		SpaceID:       in.SpaceID,
		Filename:      in.Filename,
		MediaType:     in.MediaType,
		SizeBytes:     in.SizeBytes,
		SHA256:        in.SHA256,
		StorageKey:    in.StorageKey,
		CreatedByType: in.CreatedByType,
		CreatedByID:   in.CreatedByID,
		SourceType:    in.SourceType,
		SourceID:      in.SourceID,
		Title:         in.Title,
		ExpiresAt:     in.ExpiresAt,
		CreatedAt:     seqTime(len(m.items) + 1),
	}
	m.items = append(m.items, rec)
	out := rec
	return &out, nil
}

func (m *MockArtifactStore) GetArtifact(_ context.Context, artifactID string) (*coreartifact.Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == artifactID {
			out := m.items[i]
			return &out, nil
		}
	}
	return nil, nil
}

func (m *MockArtifactStore) ListArtifactsBySpace(_ context.Context, spaceID string, q coreartifact.ListQuery, limit, offset int) ([]coreartifact.Artifact, int, error) {
	m.mu.Lock()
	var live []coreartifact.Artifact
	search := strings.ToLower(q.Search)
	for i := range m.items {
		it := m.items[i]
		if it.SpaceID != spaceID || it.DeletedAt != nil {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(it.Filename), search) && !strings.Contains(strings.ToLower(it.Title), search) {
			continue
		}
		live = append(live, it)
	}
	m.mu.Unlock()
	if q.SharedAt != nil {
		shared := live[:0]
		for _, it := range live {
			if m.shares != nil && m.shares.hasLiveShare(it.ID, *q.SharedAt) {
				shared = append(shared, it)
			}
		}
		live = shared
	}
	sort.SliceStable(live, func(i, j int) bool { return live[i].CreatedAt.After(live[j].CreatedAt) })
	page, total := paginate(live, limit, offset)
	return page, total, nil
}

func (m *MockArtifactStore) ListArtifactsBySource(_ context.Context, sourceIDs []string) (map[string][]coreartifact.Artifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := make(map[string]bool, len(sourceIDs))
	for _, id := range sourceIDs {
		want[id] = true
	}
	out := make(map[string][]coreartifact.Artifact)
	for i := len(m.items) - 1; i >= 0; i-- {
		it := m.items[i]
		if it.DeletedAt == nil && want[it.SourceID] {
			out[it.SourceID] = append(out[it.SourceID], it)
		}
	}
	return out, nil
}

func (m *MockArtifactStore) SoftDeleteArtifact(_ context.Context, artifactID string, deletedAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == artifactID && m.items[i].DeletedAt == nil {
			m.items[i].DeletedAt = &deletedAt
			return true, nil
		}
	}
	return false, nil
}

func (m *MockArtifactStore) SpaceArtifactBytes(_ context.Context, spaceID string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total int64
	for i := range m.items {
		if m.items[i].SpaceID == spaceID && m.items[i].DeletedAt == nil {
			total += m.items[i].SizeBytes
		}
	}
	return total, nil
}

func (m *MockArtifactStore) ExpireArtifacts(_ context.Context, now time.Time, limit int) ([]coreartifact.Expired, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 500
	}
	var out []coreartifact.Expired
	for i := range m.items {
		if len(out) >= limit {
			break
		}
		it := &m.items[i]
		if it.DeletedAt != nil || it.ExpiresAt == nil || it.ExpiresAt.After(now) {
			continue
		}
		at := now
		it.DeletedAt = &at
		out = append(out, coreartifact.Expired{ArtifactID: it.ID, SpaceID: it.SpaceID})
	}
	return out, nil
}

func (m *MockArtifactStore) PurgeableArtifacts(_ context.Context, before time.Time, limit int) ([]coreartifact.Purgeable, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 500
	}
	var out []coreartifact.Purgeable
	for i := range m.items {
		if len(out) >= limit {
			break
		}
		it := m.items[i]
		if it.DeletedAt == nil || it.DeletedAt.After(before) || it.StorageKey == "" {
			continue
		}
		out = append(out, coreartifact.Purgeable{
			ArtifactID: it.ID, SpaceID: it.SpaceID, SizeBytes: it.SizeBytes,
		})
	}
	return out, nil
}

func (m *MockArtifactStore) MarkArtifactPurged(_ context.Context, artifactID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == artifactID && m.items[i].StorageKey != "" {
			m.items[i].StorageKey = ""
			return true, nil
		}
	}
	return false, nil
}

// Count reports how many records exist, tombstoned ones included. Tests use it
// to prove that a failed create left none.
func (m *MockArtifactStore) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.items)
}
