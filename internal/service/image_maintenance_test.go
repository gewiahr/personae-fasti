package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"slices"
	"testing"
	"time"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/repo"
)

func TestUploadFailureReleasesReservationWithIndependentContext(t *testing.T) {
	var input bytes.Buffer
	if err := png.Encode(&input, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	images := &failedUploadRepoStub{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	storage := &failedUploadStorageStub{cancel: cancel}
	svc := NewImageService(images, &imageDeleteEntitiesStub{}, storage)
	_, err := svc.Upload(ctx, &domain.Player{ID: 3}, &domain.Game{ID: 7, ExtID: "game"}, "char", "hero", &input, int64(input.Len()))
	if err == nil || !images.reserved || !images.aborted || images.image.StorageKey == "" || images.image.ThumbKey == "" {
		t.Fatalf("err = %v, reserved = %v, aborted = %v, image = %+v", err, images.reserved, images.aborted, images.image)
	}
	if !storage.hadDeadline {
		t.Fatal("storage request did not have a deadline")
	}
}

type failedUploadRepoStub struct {
	repo.ImageRepository
	image    domain.Image
	reserved bool
	aborted  bool
}

func (*failedUploadRepoStub) GetQuota(context.Context, int) (*domain.GameImageQuota, error) {
	return &domain.GameImageQuota{MaxBytes: 100000, MaxFileBytes: 100000}, nil
}

func (*failedUploadRepoStub) ListPlayerStaleUploads(context.Context, int, time.Time, int64, int) ([]domain.Image, error) {
	return nil, nil
}

func TestAbortPlayerStaleUploads(t *testing.T) {
	images := &staleUploadRepoStub{}
	svc := NewImageService(images, nil, nil)
	if err := svc.abortPlayerStaleUploads(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if images.playerID != 3 || time.Since(images.before) < 10*time.Minute || time.Since(images.before) > 10*time.Minute+time.Second {
		t.Fatalf("player = %d, cutoff = %v", images.playerID, images.before)
	}
	if !slices.Equal(images.aborted, []int64{1, 2}) {
		t.Fatalf("aborted = %v", images.aborted)
	}
}

type staleUploadRepoStub struct {
	repo.ImageRepository
	playerID int
	before   time.Time
	aborted  []int64
}

func (r *staleUploadRepoStub) ListPlayerStaleUploads(_ context.Context, playerID int, before time.Time, afterID int64, _ int) ([]domain.Image, error) {
	r.playerID, r.before = playerID, before
	if afterID > 0 {
		return nil, nil
	}
	return []domain.Image{{ID: 1, GameID: 7}, {ID: 2, GameID: 8}}, nil
}

func (r *staleUploadRepoStub) AbortUpload(_ context.Context, image *domain.Image) (bool, error) {
	r.aborted = append(r.aborted, image.ID)
	return true, nil
}

func (r *failedUploadRepoStub) CreatePendingUpload(_ context.Context, image *domain.Image) error {
	r.image = *image
	r.reserved = true
	return nil
}

func (r *failedUploadRepoStub) AbortUpload(ctx context.Context, _ *domain.Image) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.aborted = true
	return true, nil
}

type failedUploadStorageStub struct {
	ImageObjectStorage
	hadDeadline bool
	cancel      context.CancelFunc
}

func (*failedUploadStorageStub) Configured() bool { return true }

func (s *failedUploadStorageStub) Put(ctx context.Context, _, _ string, _ []byte) error {
	_, s.hadDeadline = ctx.Deadline()
	s.cancel()
	return errors.New("storage unavailable")
}

func TestPurgeAbortedImagesRetainsKeysUntilBothObjectsDeleted(t *testing.T) {
	deleted := time.Now().Add(-2 * time.Hour)
	images := &pendingCleanupRepoStub{image: domain.Image{ID: 1, GameID: 7, ExtID: "image", StorageKey: "full", ThumbKey: "thumb", Deleted: &deleted}}
	storage := &imageCleanupStorageStub{delete: func(key string) error {
		if key == "thumb" {
			return errors.New("storage unavailable")
		}
		return nil
	}}
	purged, err := PurgeAbortedImages(context.Background(), images, storage)
	if err == nil || purged != 0 || images.purged {
		t.Fatalf("first recovery = (%d, %v), purged row = %v", purged, err, images.purged)
	}
	storage.delete = func(string) error { return nil }
	purged, err = PurgeAbortedImages(context.Background(), images, storage)
	if err != nil || purged != 1 || !images.purged {
		t.Fatalf("retry = (%d, %v), purged row = %v", purged, err, images.purged)
	}
}

type pendingCleanupRepoStub struct {
	repo.ImageRepository
	image  domain.Image
	purged bool
}

func (r *pendingCleanupRepoStub) ListAbortedUploads(_ context.Context, _ time.Time, afterID int64, _ int) ([]domain.Image, error) {
	if r.purged || afterID >= r.image.ID {
		return nil, nil
	}
	return []domain.Image{r.image}, nil
}

func (r *pendingCleanupRepoStub) PurgeAbortedUpload(_ context.Context, _ int64) (bool, error) {
	r.purged = true
	return true, nil
}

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

func (*imageDeleteEntitiesStub) GetCurrentGameCharByExt(_ context.Context, gameID int, _ string) (*domain.Char, error) {
	return &domain.Char{GameID: gameID, ID: 2}, nil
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
