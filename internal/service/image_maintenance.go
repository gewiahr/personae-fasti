package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/repo"
)

const (
	imageCleanupBatchSize = 100
	imageCleanupTimeout   = 30 * time.Second
	imagePendingGrace     = time.Hour
)

// Aborted rows remain for a grace period so a late S3 write can also be removed.
func PurgeAbortedImages(ctx context.Context, images repo.ImageRepository, storage ImageObjectStorage) (int, error) {
	before := time.Now().UTC().Add(-imagePendingGrace)
	var afterID int64
	var purged int
	var recoveryErrors []error
	for {
		batch, err := images.ListAbortedUploads(ctx, before, afterID, imageCleanupBatchSize)
		if err != nil {
			return purged, errors.Join(append(recoveryErrors, fmt.Errorf("list aborted uploads: %w", err))...)
		}
		if len(batch) == 0 {
			return purged, errors.Join(recoveryErrors...)
		}
		for _, image := range batch {
			if err := ctx.Err(); err != nil {
				return purged, errors.Join(append(recoveryErrors, err)...)
			}
			afterID = image.ID
			removed, err := purgeAbortedImage(ctx, images, storage, image)
			if err != nil {
				recoveryErrors = append(recoveryErrors, fmt.Errorf("purge aborted image %s: %w", image.ExtID, err))
			} else if removed {
				purged++
			}
		}
	}
}

func purgeAbortedImage(ctx context.Context, images repo.ImageRepository, storage ImageObjectStorage, image domain.Image) (bool, error) {
	if storage == nil || !storage.Configured() {
		return false, errors.New("image storage is not configured")
	}
	if image.StorageKey == "" || image.ThumbKey == "" {
		return false, errors.New("upload is missing its object keys")
	}
	ctx, cancel := context.WithTimeout(ctx, imageCleanupTimeout)
	defer cancel()
	if err := storage.Delete(ctx, image.StorageKey); err != nil {
		return false, fmt.Errorf("delete full image: %w", err)
	}
	if err := storage.Delete(ctx, image.ThumbKey); err != nil {
		return false, fmt.Errorf("delete thumbnail: %w", err)
	}
	return images.PurgeAbortedUpload(ctx, image.ID)
}

func PurgeDeletedImages(ctx context.Context, images repo.ImageRepository, storage ImageObjectStorage) (int, error) {
	if storage == nil || !storage.Configured() {
		return 0, errors.New("image storage is not configured")
	}

	deletedBefore := time.Now().UTC()
	var afterID int64
	var purged int
	var purgeErrors []error
	for {
		batch, err := images.ListDeletedUploads(ctx, deletedBefore, afterID, imageCleanupBatchSize)
		if err != nil {
			return purged, errors.Join(append(purgeErrors, fmt.Errorf("list deleted uploads: %w", err))...)
		}
		if len(batch) == 0 {
			return purged, errors.Join(purgeErrors...)
		}
		for _, image := range batch {
			if err := ctx.Err(); err != nil {
				return purged, errors.Join(append(purgeErrors, err)...)
			}
			removed, err := purgeDeletedImage(ctx, images, storage, image)
			if err != nil {
				purgeErrors = append(purgeErrors, fmt.Errorf("purge image %s: %w", image.ExtID, err))
			}
			if removed {
				purged++
			}
			afterID = image.ID
		}
	}
}

func purgeDeletedImage(ctx context.Context, images repo.ImageRepository, storage ImageObjectStorage, image domain.Image) (bool, error) {
	if image.StorageKey == "" || image.ThumbKey == "" {
		return false, errors.New("upload is missing its object keys")
	}
	ctx, cancel := context.WithTimeout(ctx, imageCleanupTimeout)
	defer cancel()
	if err := storage.Delete(ctx, image.StorageKey); err != nil {
		return false, fmt.Errorf("delete full image: %w", err)
	}
	if err := storage.Delete(ctx, image.ThumbKey); err != nil {
		return false, fmt.Errorf("delete thumbnail: %w", err)
	}
	removed, err := images.PurgeDeletedUpload(ctx, image.ID)
	if err != nil {
		return false, fmt.Errorf("release quota and remove image row: %w", err)
	}
	return removed, nil
}
