package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/repo"
)

func TestDeleteUploadedImageRetriesIncompleteDeletion(t *testing.T) {
	ctx := context.Background()
	player := &domain.Player{ID: 3}
	image := domain.Image{
		ID: 1, ExtID: "image-ext", EntityType: "char", EntityID: 2,
		GameID: 7, SourceType: domain.ImageSourceUploaded,
		Status: domain.ImageStatusComplete, StorageKey: "full.webp", ThumbKey: "thumb.webp",
	}
	images := &imageDeleteRepoStub{image: image}
	var calls []string
	thumbnailUnavailable := true
	storage := &imageCleanupStorageStub{delete: func(key string) error {
		if images.image.Status != domain.ImageStatusDeleted || images.purged {
			t.Fatal("must mark the image deleted before removing objects and release quota after")
		}
		calls = append(calls, key)
		if key == image.ThumbKey && thumbnailUnavailable {
			return errors.New("thumbnail unavailable")
		}
		return nil
	}}
	svc := NewImageService(images, &imageDeleteEntitiesStub{}, storage)

	if err := svc.Delete(ctx, player, &domain.Game{ID: 7}, image.ExtID); err == nil || images.purged {
		t.Fatalf("first delete: err = %v, purged = %v, want error and retained quota", err, images.purged)
	}
	thumbnailUnavailable = false
	if err := svc.Delete(ctx, player, &domain.Game{ID: 7}, image.ExtID); err != nil || !images.purged {
		t.Fatalf("retry delete: err = %v, purged = %v, want success and released quota", err, images.purged)
	}
	if want := []string{image.StorageKey, image.ThumbKey, image.StorageKey, image.ThumbKey}; !slices.Equal(calls, want) {
		t.Fatalf("delete calls = %v, want %v", calls, want)
	}
}

type imageDeleteRepoStub struct {
	repo.ImageRepository
	image  domain.Image
	purged bool
}

func (r *imageDeleteRepoStub) GetByExt(_ context.Context, gameID int, imageExt string, includeDeletedUploads bool) (*domain.Image, error) {
	if r.image.GameID != gameID || r.image.ExtID != imageExt || (r.image.Status == domain.ImageStatusDeleted && !includeDeletedUploads) {
		return nil, nil
	}
	image := r.image
	return &image, nil
}

func (r *imageDeleteRepoStub) SoftDelete(_ context.Context, _ *domain.Image) error {
	if r.image.Status != domain.ImageStatusComplete {
		return repo.ErrNotFound
	}
	r.image.Status = domain.ImageStatusDeleted
	return nil
}

func (r *imageDeleteRepoStub) PurgeDeletedUpload(_ context.Context, _ int64) (bool, error) {
	r.purged = true
	return true, nil
}

type imageDeleteEntitiesStub struct {
	repo.EntitiesRepository
}

func (*imageDeleteEntitiesStub) GetCurrentGameCharByID(_ context.Context, gameID, entityID int) (*domain.Char, error) {
	return &domain.Char{GameID: gameID, ID: entityID}, nil
}

func TestPurgeDeletedImagesRetriesAfterThumbnailDeleteFailure(t *testing.T) {
	ctx := context.Background()
	image := domain.Image{ID: 1, ExtID: "image-ext", StorageKey: "full.webp", ThumbKey: "thumb.webp"}
	deleteFailure := errors.New("storage unavailable")
	var calls []string
	deleteThumbnailFails := true
	images := &imageCleanupRepoStub{
		image: image,
		onPurge: func() {
			calls = append(calls, "release quota")
		},
	}
	storage := &imageCleanupStorageStub{delete: func(key string) error {
		calls = append(calls, key)
		if key == image.ThumbKey && deleteThumbnailFails {
			return deleteFailure
		}
		return nil
	}}

	if purged, err := PurgeDeletedImages(ctx, images, storage); purged != 0 || !errors.Is(err, deleteFailure) {
		t.Fatalf("first purge = (%d, %v), want (0, storage error)", purged, err)
	}
	if want := []string{image.StorageKey, image.ThumbKey}; !slices.Equal(calls, want) {
		t.Fatalf("first purge calls = %v, want %v", calls, want)
	}

	calls = nil
	deleteThumbnailFails = false
	if purged, err := PurgeDeletedImages(ctx, images, storage); purged != 1 || err != nil {
		t.Fatalf("second purge = (%d, %v), want (1, nil)", purged, err)
	}
	if want := []string{image.StorageKey, image.ThumbKey, "release quota"}; !slices.Equal(calls, want) {
		t.Fatalf("second purge calls = %v, want %v", calls, want)
	}
}

type imageCleanupRepoStub struct {
	repo.ImageRepository
	image   domain.Image
	purged  bool
	onPurge func()
}

func (r *imageCleanupRepoStub) ListDeletedUploads(_ context.Context, _ time.Time, afterID int64, _ int) ([]domain.Image, error) {
	if r.purged || afterID >= r.image.ID {
		return nil, nil
	}
	return []domain.Image{r.image}, nil
}

func (r *imageCleanupRepoStub) PurgeDeletedUpload(_ context.Context, _ int64) (bool, error) {
	r.onPurge()
	r.purged = true
	return true, nil
}

type imageCleanupStorageStub struct {
	ImageObjectStorage
	delete func(key string) error
}

func (*imageCleanupStorageStub) Configured() bool { return true }

func (s *imageCleanupStorageStub) Delete(_ context.Context, key string) error {
	return s.delete(key)
}
