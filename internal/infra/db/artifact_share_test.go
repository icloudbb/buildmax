package db

import (
	"testing"
	"time"

	coreartifact "github.com/icloudbb/buildmax/internal/core/artifact"
)

// These need a real database: a share's whole contract is the join to its
// artifact and the conditional revoke, neither of which a mock proves. They
// skip without BUILDMAX_TEST_DSN, like every store test here.

func newTestShare(t *testing.T, s *Store, artifactID, spaceID, tokenHash string, expiresAt *time.Time) string {
	t.Helper()
	rec, err := s.CreateArtifactShare(t.Context(), coreartifact.CreateShareInput{
		ArtifactID:    artifactID,
		SpaceID:       spaceID,
		TokenSHA256:   tokenHash,
		CreatedByType: coreartifact.CreatorUser,
		CreatedByID:   "u_1",
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		t.Fatalf("CreateArtifactShare: %v", err)
	}
	return rec.ShareID
}

func TestCreateAndResolveShareByTokenHash(t *testing.T) {
	s, ctx := newTestStore(t)
	spaceID := newTestSpace(t, s, newTestUser(t, s, "share-resolve"))
	artifactID := newTestArtifact(t, s, spaceID, 100, nil)
	shareID := newTestShare(t, s, artifactID, spaceID, "hash-a", nil)

	resolved, err := s.GetArtifactShareByTokenHash(ctx, "hash-a")
	if err != nil || resolved == nil {
		t.Fatalf("resolve: %v, resolved=%v", err, resolved)
	}
	if resolved.Share.ShareID != shareID {
		t.Errorf("share id = %q, want %q", resolved.Share.ShareID, shareID)
	}
	if resolved.Share.ArtifactID != artifactID || resolved.Artifact.ID != artifactID {
		t.Errorf("resolved artifact = %q/%q, want %q", resolved.Share.ArtifactID, resolved.Artifact.ID, artifactID)
	}
	if resolved.Share.SpaceID != spaceID {
		t.Errorf("space = %q, want %q", resolved.Share.SpaceID, spaceID)
	}
}

func TestResolveUnknownTokenIsNil(t *testing.T) {
	s, ctx := newTestStore(t)
	resolved, err := s.GetArtifactShareByTokenHash(ctx, "nothing")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved != nil {
		t.Errorf("resolved = %+v, want nil for an unknown token", resolved)
	}
}

// A tombstoned artifact still resolves through the store (the store applies no
// liveness filter), so the service layer can turn it into the same 404 an
// unknown token gives. What matters here is the store returns it with the
// tombstone visible rather than hiding it or erroring.
func TestResolveShareReflectsATombstonedArtifact(t *testing.T) {
	s, ctx := newTestStore(t)
	spaceID := newTestSpace(t, s, newTestUser(t, s, "share-tombstone"))
	artifactID := newTestArtifact(t, s, spaceID, 100, nil)
	newTestShare(t, s, artifactID, spaceID, "hash-b", nil)

	if _, err := s.SoftDeleteArtifact(ctx, artifactID, time.Now().UTC()); err != nil {
		t.Fatalf("SoftDeleteArtifact: %v", err)
	}
	resolved, err := s.GetArtifactShareByTokenHash(ctx, "hash-b")
	if err != nil || resolved == nil {
		t.Fatalf("resolve after delete: %v, resolved=%v", err, resolved)
	}
	if !resolved.Artifact.Deleted() {
		t.Error("resolved artifact is not marked tombstoned")
	}
}

func TestRevokeShareIsConditionalAndScoped(t *testing.T) {
	s, ctx := newTestStore(t)
	spaceID := newTestSpace(t, s, newTestUser(t, s, "share-revoke"))
	artifactID := newTestArtifact(t, s, spaceID, 100, nil)
	otherArtifact := newTestArtifact(t, s, spaceID, 100, nil)
	shareID := newTestShare(t, s, artifactID, spaceID, "hash-c", nil)

	// A share cannot be revoked through an artifact it does not belong to.
	if changed, err := s.RevokeArtifactShare(ctx, otherArtifact, shareID, time.Now().UTC()); err != nil || changed {
		t.Fatalf("cross-artifact revoke: changed=%v err=%v, want no change", changed, err)
	}
	// The first revoke changes it; the second is a no-op.
	if changed, err := s.RevokeArtifactShare(ctx, artifactID, shareID, time.Now().UTC()); err != nil || !changed {
		t.Fatalf("first revoke: changed=%v err=%v, want change", changed, err)
	}
	if changed, err := s.RevokeArtifactShare(ctx, artifactID, shareID, time.Now().UTC()); err != nil || changed {
		t.Fatalf("second revoke: changed=%v err=%v, want no change", changed, err)
	}
	resolved, err := s.GetArtifactShareByTokenHash(ctx, "hash-c")
	if err != nil || resolved == nil || resolved.Share.RevokedAt == nil {
		t.Fatalf("resolve after revoke: err=%v revoked=%v", err, resolved)
	}
}

func TestListAndRetrievalCount(t *testing.T) {
	s, ctx := newTestStore(t)
	spaceID := newTestSpace(t, s, newTestUser(t, s, "share-list"))
	artifactID := newTestArtifact(t, s, spaceID, 100, nil)
	shareID := newTestShare(t, s, artifactID, spaceID, "hash-d", nil)
	newTestShare(t, s, artifactID, spaceID, "hash-e", nil)

	shares, err := s.ListArtifactShares(ctx, artifactID)
	if err != nil || len(shares) != 2 {
		t.Fatalf("list: %v, n=%d, want 2", err, len(shares))
	}

	if err := s.RecordArtifactShareRetrieval(ctx, shareID, time.Now().UTC()); err != nil {
		t.Fatalf("record retrieval: %v", err)
	}
	resolved, err := s.GetArtifactShareByTokenHash(ctx, "hash-d")
	if err != nil || resolved == nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Share.RetrievalCount != 1 || resolved.Share.LastRetrievedAt == nil {
		t.Errorf("retrieval count = %d, last = %v, want 1 and a timestamp",
			resolved.Share.RetrievalCount, resolved.Share.LastRetrievedAt)
	}
}

// The list's share filter and the share summary are one join each; only a real
// database proves they count a live link and ignore a revoked or lapsed one, and
// that the count and the page agree.
func TestListArtifactsByShareStateAndSearch(t *testing.T) {
	s, ctx := newTestStore(t)
	spaceID := newTestSpace(t, s, newTestUser(t, s, "share-list"))
	now := time.Now().UTC().Truncate(time.Second)
	later, earlier, past := now.Add(48*time.Hour), now.Add(24*time.Hour), now.Add(-time.Hour)

	shared := newTestArtifact(t, s, spaceID, 1, nil)
	openShared := newTestArtifact(t, s, spaceID, 1, nil)
	revoked := newTestArtifact(t, s, spaceID, 1, nil)
	lapsed := newTestArtifact(t, s, spaceID, 1, nil)
	if err := s.db.Model(&artifactRow{}).Where("public_id = ?", lapsed).
		Updates(map[string]any{"filename": "Quarterly-NOTES.txt", "title": ""}).Error; err != nil {
		t.Fatalf("rename: %v", err)
	}
	hash := func() string { return "h-" + testPublicID(t) }
	newTestShare(t, s, shared, spaceID, hash(), &later)
	newTestShare(t, s, shared, spaceID, hash(), &earlier)
	newTestShare(t, s, openShared, spaceID, hash(), &later)
	newTestShare(t, s, openShared, spaceID, hash(), nil)
	gone := newTestShare(t, s, revoked, spaceID, hash(), &later)
	if _, err := s.RevokeArtifactShare(ctx, revoked, gone, now); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	newTestShare(t, s, lapsed, spaceID, hash(), &past)

	items, total, err := s.ListArtifactsBySpace(ctx, spaceID, coreartifact.ListQuery{SharedAt: &now}, 50, 0)
	if err != nil {
		t.Fatalf("shared list: %v", err)
	}
	got := map[string]bool{}
	for _, it := range items {
		got[it.ID] = true
	}
	if total != 2 || len(items) != 2 || !got[shared] || !got[openShared] {
		t.Errorf("shared list = %v (total %d), want %s and %s", got, total, shared, openShared)
	}

	states, err := s.LiveShareStates(ctx, []string{shared, openShared, revoked, lapsed}, now)
	if err != nil {
		t.Fatalf("LiveShareStates: %v", err)
	}
	if len(states) != 2 {
		t.Fatalf("states = %+v, want only the two shared artifacts", states)
	}
	if st := states[shared]; st.LiveLinks != 2 || st.ExpiresAt == nil || !st.ExpiresAt.Equal(later) {
		t.Errorf("shared state = %+v, want 2 links expiring %v", st, later)
	}
	if st := states[openShared]; st.LiveLinks != 2 || st.ExpiresAt != nil {
		t.Errorf("open state = %+v, want 2 links and no expiry", st)
	}

	items, total, err = s.ListArtifactsBySpace(ctx, spaceID, coreartifact.ListQuery{Search: "notes"}, 50, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != lapsed {
		t.Errorf("search = %+v (total %d), want only %s", items, total, lapsed)
	}
}
