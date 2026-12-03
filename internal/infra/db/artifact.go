package db

import (
	"context"
	"errors"
	"time"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreartifact "github.com/icloudbb/buildmax/internal/core/artifact"
	"github.com/icloudbb/buildmax/internal/util"
	"gorm.io/gorm"
)

// artifactRow is the artifact table.
//
// The columns are deliberately bounded and queryable, with no free-form
// metadata JSON: durable metadata is exactly the place where prompts, file
// contents, and credentials leak in when a column will take anything. A new
// product behavior earns a new column.
type artifactRow struct {
	ID         uint64 `gorm:"primaryKey;autoIncrement"`
	PublicID   string `gorm:"column:public_id;type:char(20) CHARACTER SET ascii COLLATE ascii_bin;uniqueIndex:uq_artifact_public_id;not null"`
	SpaceID    uint64 `gorm:"column:space_id;not null;index:idx_artifact_space_created,priority:1"`
	Filename   string `gorm:"type:varchar(512);not null"`
	MediaType  string `gorm:"column:media_type;type:varchar(255)"`
	SizeBytes  int64  `gorm:"column:size_bytes;not null"`
	SHA256     string `gorm:"column:sha256;type:varchar(64);not null"`
	StorageKey string `gorm:"column:storage_key;type:varchar(1024);not null"`
	// The creator and the source stay opaque handles under their type columns:
	// an artifact can come from a run, a conversation, or an upload, and the
	// producer can be a worker rather than a user.
	CreatedByType string     `gorm:"column:created_by_type;type:varchar(32);not null"`
	CreatedByID   string     `gorm:"column:created_by_id;type:varchar(64)"`
	SourceType    string     `gorm:"column:source_type;type:varchar(32);not null"`
	SourceID      string     `gorm:"column:source_id;type:varchar(64);index"`
	Title         string     `gorm:"type:varchar(255)"`
	DeletedAt     *time.Time `gorm:"column:deleted_at;index"`
	ExpiresAt     *time.Time `gorm:"column:expires_at;index"`
	CreatedAt     time.Time  `gorm:"autoCreateTime;index:idx_artifact_space_created,priority:2"`
}

func (artifactRow) TableName() string { return "artifact" }

// artifactReadRow is the row plus its space's handle.
type artifactReadRow struct {
	Row           artifactRow `gorm:"embedded"`
	SpacePublicID string      `gorm:"column:space_public_id"`
}

func (s *Store) artifactSelect(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&artifactRow{}).
		Select("artifact.*, t.public_id AS space_public_id").
		Joins("INNER JOIN space t ON t.id = artifact.space_id")
}

func toArtifact(row *artifactReadRow) *coreartifact.Artifact {
	if row == nil {
		return nil
	}
	return &coreartifact.Artifact{
		ID:            row.Row.PublicID,
		SpaceID:       row.SpacePublicID,
		Filename:      row.Row.Filename,
		MediaType:     row.Row.MediaType,
		SizeBytes:     row.Row.SizeBytes,
		SHA256:        row.Row.SHA256,
		StorageKey:    row.Row.StorageKey,
		CreatedByType: row.Row.CreatedByType,
		CreatedByID:   row.Row.CreatedByID,
		SourceType:    row.Row.SourceType,
		SourceID:      row.Row.SourceID,
		Title:         row.Row.Title,
		DeletedAt:     row.Row.DeletedAt,
		ExpiresAt:     row.Row.ExpiresAt,
		CreatedAt:     row.Row.CreatedAt,
	}
}

func toArtifacts(rows []artifactReadRow) []coreartifact.Artifact {
	out := make([]coreartifact.Artifact, len(rows))
	for i := range rows {
		out[i] = *toArtifact(&rows[i])
	}
	return out
}

// CreateArtifact records one artifact. The ID is supplied by the caller, which
// reserved it before streaming so the storage key could be derived from it.
func (s *Store) CreateArtifact(ctx context.Context, in coreartifact.CreateInput) (*coreartifact.Artifact, error) {
	spaceKey, err := lookupKey(ctx, s.db, "space", in.SpaceID)
	if err != nil {
		return nil, err
	}
	id, ok := util.CanonicalPublicID(in.ArtifactID)
	if !ok {
		return nil, apierr.ErrNotFound
	}
	row := artifactRow{
		PublicID:      id,
		SpaceID:       spaceKey,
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
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	return toArtifact(&artifactReadRow{Row: row, SpacePublicID: canonicalPublicID(in.SpaceID)}), nil
}

// GetArtifact returns the artifact including a tombstoned one; the caller
// decides what a deleted artifact means for its route.
func (s *Store) GetArtifact(ctx context.Context, artifactID string) (*coreartifact.Artifact, error) {
	id, ok := util.CanonicalPublicID(artifactID)
	if !ok {
		return nil, nil
	}
	var row artifactReadRow
	err := s.artifactSelect(ctx).Where("artifact.public_id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toArtifact(&row), nil
}

// ListArtifactsBySpace returns the space's live artifacts, newest first.
func (s *Store) ListArtifactsBySpace(ctx context.Context, spaceID string, query coreartifact.ListQuery, limit, offset int) ([]coreartifact.Artifact, int, error) {
	limit, offset = capPage(limit, offset)
	spaceKey, err := lookupKey(ctx, s.db, "space", spaceID)
	if errors.Is(err, apierr.ErrNotFound) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := narrowArtifacts(s.db.WithContext(ctx).Model(&artifactRow{}), spaceKey, query).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []artifactReadRow
	q := narrowArtifacts(s.artifactSelect(ctx), spaceKey, query).
		Order("artifact.created_at DESC, artifact.id DESC")
	if limit > 0 {
		q = q.Limit(limit).Offset(offset)
	}
	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return toArtifacts(list), int(total), nil
}

// narrowArtifacts applies a list query to the space's live artifacts, so the
// count and the page select the same rows. Columns are qualified because the
// page query joins space.
func narrowArtifacts(q *gorm.DB, spaceKey uint64, query coreartifact.ListQuery) *gorm.DB {
	q = q.Where("artifact.space_id = ? AND artifact.deleted_at IS NULL", spaceKey)
	if query.Search != "" {
		like := "%" + query.Search + "%"
		q = q.Where("(artifact.filename LIKE ? OR artifact.title LIKE ?)", like, like)
	}
	if query.SharedAt != nil {
		q = q.Where("EXISTS (SELECT 1 FROM artifact_share s WHERE s.artifact_id = artifact.id"+
			" AND s.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at > ?))", query.SharedAt.UTC())
	}
	return q
}

// ListArtifactsBySource groups a set of producing operations' artifacts.
//
// Sources with nothing published are absent from the map rather than present
// with an empty slice, so a caller has to treat a miss as "produced none".
func (s *Store) ListArtifactsBySource(ctx context.Context, sourceIDs []string) (map[string][]coreartifact.Artifact, error) {
	if len(sourceIDs) == 0 {
		return map[string][]coreartifact.Artifact{}, nil
	}
	var list []artifactReadRow
	err := s.artifactSelect(ctx).
		Where("artifact.source_id IN ? AND artifact.deleted_at IS NULL", sourceIDs).
		Order("artifact.created_at DESC, artifact.id DESC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string][]coreartifact.Artifact, len(sourceIDs))
	for i := range list {
		out[list[i].Row.SourceID] = append(out[list[i].Row.SourceID], *toArtifact(&list[i]))
	}
	return out, nil
}

// SoftDeleteArtifact tombstones the artifact, which is what makes deletion take
// effect at the authorization boundary immediately. Removing the object itself
// happens later under retention policy.
//
// The update is conditional on the row still being live, so two concurrent
// deletes produce one audit-worthy change and one no-op rather than two.
func (s *Store) SoftDeleteArtifact(ctx context.Context, artifactID string, deletedAt time.Time) (bool, error) {
	id, ok := util.CanonicalPublicID(artifactID)
	if !ok {
		return false, nil
	}
	res := s.db.WithContext(ctx).Model(&artifactRow{}).
		Where("public_id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", deletedAt)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// SpaceArtifactBytes sums what the space's live artifacts hold.
//
// Computed rather than kept as a running total, for the reason the run and
// token counts are: a stored counter has to be corrected by every path that
// creates, deletes, or expires an artifact, and one that drifts is worse than
// one that costs a scan. The outer COALESCE is what keeps an empty result set
// from scanning NULL.
func (s *Store) SpaceArtifactBytes(ctx context.Context, spaceID string) (int64, error) {
	spaceKey, err := lookupKey(ctx, s.db, "space", spaceID)
	if errors.Is(err, apierr.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var total int64
	err = s.db.WithContext(ctx).Model(&artifactRow{}).
		Select("COALESCE(SUM(size_bytes), 0)").
		Where("space_id = ? AND deleted_at IS NULL", spaceKey).
		Scan(&total).Error
	return total, err
}

// ExpireArtifacts tombstones live artifacts whose expiry has passed.
//
// The rows are read before the update so the sweep can say which artifacts it
// took. An expiry is the one tombstone nobody asked for, so it is the one that
// most needs a record naming what went.
func (s *Store) ExpireArtifacts(ctx context.Context, now time.Time, limit int) ([]coreartifact.Expired, error) {
	if now.IsZero() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 500
	}
	var rows []artifactReadRow
	err := s.artifactSelect(ctx).
		Where("artifact.deleted_at IS NULL AND artifact.expires_at IS NOT NULL AND artifact.expires_at <= ?", now).
		Order("artifact.expires_at ASC, artifact.id ASC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]coreartifact.Expired, 0, len(rows))
	for i := range rows {
		// One at a time, conditional on the row still being live, so a
		// concurrent delete wins and is not reported here as an expiry. A bulk
		// update would be one statement and could not tell the two apart.
		changed, err := s.SoftDeleteArtifact(ctx, rows[i].Row.PublicID, now)
		if err != nil {
			return out, err
		}
		if !changed {
			continue
		}
		out = append(out, coreartifact.Expired{
			ArtifactID: rows[i].Row.PublicID,
			SpaceID:    rows[i].SpacePublicID,
		})
	}
	return out, nil
}

// PurgeableArtifacts returns tombstoned artifacts whose bytes are still held.
//
// The cutoff is the tombstone time plus the deployment's grace period, so an
// artifact deleted a moment ago is not swept when the operator asked for a
// window. A non-empty storage key is what marks the object as still present.
func (s *Store) PurgeableArtifacts(ctx context.Context, before time.Time, limit int) ([]coreartifact.Purgeable, error) {
	if before.IsZero() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 500
	}
	var rows []artifactReadRow
	err := s.artifactSelect(ctx).
		Where("artifact.deleted_at IS NOT NULL AND artifact.deleted_at <= ? AND artifact.storage_key <> ''", before).
		Order("artifact.deleted_at ASC, artifact.id ASC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]coreartifact.Purgeable, len(rows))
	for i := range rows {
		out[i] = coreartifact.Purgeable{
			ArtifactID: rows[i].Row.PublicID,
			SpaceID:    rows[i].SpacePublicID,
			SizeBytes:  rows[i].Row.SizeBytes,
		}
	}
	return out, nil
}

// MarkArtifactPurged clears the storage key once the object is gone.
//
// Conditional on the key still being set, so two servers sweeping the same
// artifact reclaim it once as far as any count is concerned. Removing the
// object twice is already harmless — ContentStore.RemoveArtifact treats absent
// content as success — but a doubled byte total in the trail is not.
func (s *Store) MarkArtifactPurged(ctx context.Context, artifactID string) (bool, error) {
	id, ok := util.CanonicalPublicID(artifactID)
	if !ok {
		return false, nil
	}
	res := s.db.WithContext(ctx).Model(&artifactRow{}).
		Where("public_id = ? AND storage_key <> ''", id).
		Update("storage_key", "")
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
