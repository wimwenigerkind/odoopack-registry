package database

import (
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

// backfillBuilds gives every version that was ready before the builds table
// existed a row there, so its digest still resolves once a rebuild or a delete
// and resync replaces the version row. It runs once, when the table is new.
func backfillBuilds(db *gorm.DB) error {
	return db.Exec(`
INSERT INTO builds (id, created_at, addon_id, version, commit_sha, digest, storage_key, size_bytes)
SELECT gen_random_uuid(), COALESCE(built_at, updated_at), addon_id, version, ref_value, content_hash, storage_key, size_bytes
FROM addon_versions
WHERE status = ? AND content_hash <> '' AND storage_key <> ''
ON CONFLICT (addon_id, digest) DO NOTHING`, models.StatusReady).Error
}
