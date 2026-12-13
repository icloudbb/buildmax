package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/icloudbb/buildmax/internal/core/apierr"
	coreplugin "github.com/icloudbb/buildmax/internal/core/plugin"
)

// uploadedPluginPackageRow is one package a run uploaded for its Task. The
// digest is unique: the bytes are content-addressed, so a second upload of the
// same package reuses the first record rather than storing it again. Which Task
// may load it is recorded on the environment entries that name the digest, not
// here.
type uploadedPluginPackageRow struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement"`
	Digest     string    `gorm:"type:varchar(128);not null;uniqueIndex:ux_uploaded_plugin_package_digest"`
	PluginName string    `gorm:"type:varchar(128);not null"`
	Version    string    `gorm:"type:varchar(64);not null"`
	ObjectKey  string    `gorm:"type:varchar(512);not null"`
	SizeBytes  int64     `gorm:"not null;default:0"`
	Inspection string    `gorm:"type:text"`
	CreatedAt  time.Time `gorm:"autoCreateTime"`
}

func (uploadedPluginPackageRow) TableName() string { return "uploaded_plugin_package" }

// PutUploadedPluginPackage records pkg unless its digest is recorded already,
// and returns the record the digest names.
func (s *Store) PutUploadedPluginPackage(ctx context.Context, pkg coreplugin.UploadedPackage) (*coreplugin.UploadedPackage, error) {
	inspection, err := json.Marshal(pkg.Inspection)
	if err != nil {
		return nil, fmt.Errorf("encode inspection: %w", err)
	}
	row := uploadedPluginPackageRow{
		Digest:     pkg.Digest,
		PluginName: pkg.PluginName,
		Version:    pkg.Version,
		ObjectKey:  pkg.ObjectKey,
		SizeBytes:  pkg.SizeBytes,
		Inspection: string(inspection),
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil && !isDuplicateKey(err) {
		return nil, err
	}
	return s.GetUploadedPluginPackage(ctx, pkg.Digest)
}

// GetUploadedPluginPackage returns the record for digest.
func (s *Store) GetUploadedPluginPackage(ctx context.Context, digest string) (*coreplugin.UploadedPackage, error) {
	var row uploadedPluginPackageRow
	if err := s.db.WithContext(ctx).Where("digest = ?", digest).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.ErrNotFound
		}
		return nil, err
	}
	out := &coreplugin.UploadedPackage{
		Digest:     row.Digest,
		PluginName: row.PluginName,
		Version:    row.Version,
		ObjectKey:  row.ObjectKey,
		SizeBytes:  row.SizeBytes,
		CreatedAt:  row.CreatedAt,
	}
	if row.Inspection != "" {
		_ = json.Unmarshal([]byte(row.Inspection), &out.Inspection)
	}
	return out, nil
}
