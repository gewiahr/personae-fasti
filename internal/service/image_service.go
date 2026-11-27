package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/validation"
	"personae-fasti/internal/repo"
)

const (
	externalImageURLMaxLength = 2048
	imageObjectUploadTimeout  = 20 * time.Second
	imageAbortTimeout         = 5 * time.Second
	imageStaleUploadAge       = 10 * time.Minute
	imageStaleUploadBatchSize = 100
)

type ImageService struct {
	images   repo.ImageRepository
	entities repo.EntitiesRepository
	storage  ImageObjectStorage
}

type ImageObjectStorage interface {
	Configured() bool
	Put(ctx context.Context, key, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
	PublicURL(key string) string
}

func NewImageService(images repo.ImageRepository, entities repo.EntitiesRepository, storage ImageObjectStorage) *ImageService {
	return &ImageService{images: images, entities: entities, storage: storage}
}

func (s *ImageService) List(ctx context.Context, player *domain.Player, game *domain.Game, entityType, entityExt string) ([]dto.ImageInfo, error) {
	entityID, hiddenBy, err := s.resolveEntityByExt(ctx, game.ID, entityType, entityExt)
	if err != nil {
		return nil, err
	}
	if err := ensureHiddenContentEditable(hiddenBy, player.ID); err != nil {
		return nil, err
	}

	images, err := s.images.ListByEntity(ctx, game.ID, entityType, entityID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения изображений", err)
	}
	result := make([]dto.ImageInfo, len(images))
	for i := range images {
		result[i] = s.imageToInfo(&images[i])
	}
	return result, nil
}

func (s *ImageService) CreateExternal(ctx context.Context, player *domain.Player, game *domain.Game, entityType, entityExt, rawURL string) (*dto.ImageInfo, error) {
	entityID, hiddenBy, err := s.resolveEntityByExt(ctx, game.ID, entityType, entityExt)
	if err != nil {
		return nil, err
	}
	if err := ensureHiddenContentEditable(hiddenBy, player.ID); err != nil {
		return nil, err
	}

	externalURL, err := validateExternalImageURL(rawURL)
	if err != nil {
		return nil, err
	}
	image, err := s.images.CreateExternal(ctx, &domain.Image{
		EntityType:  entityType,
		EntityID:    entityID,
		GameID:      game.ID,
		UploadedBy:  player.ID,
		SourceType:  domain.ImageSourceExternal,
		ExternalURL: externalURL,
		Status:      domain.ImageStatusComplete,
	})
	if err != nil {
		return nil, e.NewInternalError("Ошибка сохранения изображения", err)
	}
	info := s.imageToInfo(image)
	return &info, nil
}

func (s *ImageService) Upload(ctx context.Context, player *domain.Player, game *domain.Game, entityType, entityExt string, reader io.Reader, fileSize int64) (*dto.ImageInfo, error) {
	entityID, hiddenBy, err := s.resolveEntityByExt(ctx, game.ID, entityType, entityExt)
	if err != nil {
		return nil, err
	}
	if err := ensureHiddenContentEditable(hiddenBy, player.ID); err != nil {
		return nil, err
	}
	if err := s.abortPlayerStaleUploads(ctx, player.ID); err != nil {
		return nil, e.NewInternalError("Ошибка восстановления незавершённых загрузок", err)
	}
	quota, err := s.images.GetQuota(ctx, game.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения квоты изображений", err)
	}
	if quota.MaxBytes <= 0 {
		return nil, e.NewForbiddenError("Загрузка файлов для этой игры недоступна")
	}
	if fileSize > quota.MaxFileBytes {
		return nil, e.NewFieldValidationError(map[string]string{"file": "Файл превышает допустимый размер"})
	}
	if s.storage == nil || !s.storage.Configured() {
		return nil, e.NewInternalError("Хранилище изображений не настроено", fmt.Errorf("image storage is not configured"))
	}

	processed, err := processUploadedImage(reader, quota.MaxFileBytes)
	if err != nil {
		return nil, e.NewFieldValidationError(map[string]string{"file": err.Error()})
	}
	imageExt, err := randomImageExt()
	if err != nil {
		return nil, e.NewInternalError("Ошибка создания идентификатора изображения", err)
	}
	if game == nil || game.ExtID == "" {
		return nil, e.NewInternalError("Текущая игра не загружена", fmt.Errorf("current game ext is missing"))
	}
	baseKey := fmt.Sprintf("img/%s/%s/%s/%s", game.ExtID, entityType, entityExt, imageExt)
	image := &domain.Image{
		ExtID:       imageExt,
		EntityType:  entityType,
		EntityID:    entityID,
		GameID:      game.ID,
		UploadedBy:  player.ID,
		SourceType:  domain.ImageSourceUploaded,
		StorageKey:  baseKey + ".webp",
		ThumbKey:    baseKey + "_thumb.webp",
		ContentType: "image/webp",
		ByteSize:    int64(len(processed.full) + len(processed.thumbnail)),
		Width:       processed.width,
		Height:      processed.height,
		Checksum:    processed.checksum,
		Status:      domain.ImageStatusPending,
	}
	if err := s.images.CreatePendingUpload(ctx, image); err != nil {
		return nil, s.uploadRepoError(err)
	}

	abort := func(cause error) error {
		abortContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), imageAbortTimeout)
		_, abortErr := s.images.AbortUpload(abortContext, image)
		cancel()
		if abortErr != nil {
			return errors.Join(cause, fmt.Errorf("abort image upload: %w", abortErr))
		}
		return cause
	}
	put := func(key string, data []byte) error {
		putContext, cancel := context.WithTimeout(ctx, imageObjectUploadTimeout)
		defer cancel()
		return s.storage.Put(putContext, key, image.ContentType, data)
	}
	if err := put(image.StorageKey, processed.full); err != nil {
		return nil, e.NewInternalError("Ошибка загрузки изображения", abort(err))
	}
	if err := put(image.ThumbKey, processed.thumbnail); err != nil {
		return nil, e.NewInternalError("Ошибка загрузки миниатюры", abort(err))
	}
	completed, err := s.images.CompleteUpload(ctx, image)
	if err != nil {
		return nil, e.NewInternalError("Ошибка завершения загрузки изображения", abort(err))
	}
	info := s.imageToInfo(completed)
	return &info, nil
}

func (s *ImageService) abortPlayerStaleUploads(ctx context.Context, playerID int) error {
	before := time.Now().UTC().Add(-imageStaleUploadAge)
	var afterID int64
	for {
		images, err := s.images.ListPlayerStaleUploads(ctx, playerID, before, afterID, imageStaleUploadBatchSize)
		if err != nil {
			return fmt.Errorf("list stale uploads: %w", err)
		}
		if len(images) == 0 {
			return nil
		}
		for _, image := range images {
			if _, err := s.images.AbortUpload(ctx, &image); err != nil {
				return fmt.Errorf("abort stale upload %d: %w", image.ID, err)
			}
			afterID = image.ID
		}
	}
}

func (s *ImageService) uploadRepoError(err error) error {
	switch err {
	case repo.ErrUploadDisabled:
		return e.NewForbiddenError("Загрузка файлов для этой игры недоступна")
	case repo.ErrQuotaExceeded:
		return e.NewFieldValidationError(map[string]string{"file": "Недостаточно места в хранилище игры"})
	case repo.ErrImageLimit:
		return e.NewFieldValidationError(map[string]string{"file": "Достигнут лимит изображений игры"})
	default:
		return e.NewInternalError("Ошибка резервирования места для изображения", err)
	}
}

func (s *ImageService) SetMain(ctx context.Context, player *domain.Player, game *domain.Game, imageExt string) (*dto.ImageInfo, error) {
	image, err := s.getEditableImage(ctx, player, game, imageExt, false)
	if err != nil {
		return nil, err
	}
	image, err = s.images.SetMain(ctx, image)
	if err != nil {
		if err == repo.ErrNotFound {
			return nil, e.NewNotFoundError("Изображение не найдено")
		}
		return nil, e.NewInternalError("Ошибка изменения главного изображения", err)
	}
	info := s.imageToInfo(image)
	return &info, nil
}

func (s *ImageService) Delete(ctx context.Context, player *domain.Player, game *domain.Game, imageExt string) error {
	image, err := s.getEditableImage(ctx, player, game, imageExt, true)
	if err != nil {
		return err
	}
	uploaded := image.SourceType == domain.ImageSourceUploaded
	if uploaded && (s.storage == nil || !s.storage.Configured()) {
		return e.NewInternalError("Хранилище изображений не настроено", fmt.Errorf("image storage is not configured"))
	}

	if image.Status != domain.ImageStatusDeleted {
		if err := s.images.SoftDelete(ctx, image); err != nil {
			if err == repo.ErrNotFound {
				return e.NewNotFoundError("Изображение не найдено")
			}
			return e.NewInternalError("Ошибка удаления изображения", err)
		}
	}
	if uploaded {
		if _, err := purgeDeletedImage(ctx, s.images, s.storage, *image); err != nil {
			return e.NewInternalError("Не удалось завершить удаление изображения. Попробуйте ещё раз", err)
		}
	}
	return nil
}

func (s *ImageService) GetQuota(ctx context.Context, player *domain.Player, game *domain.Game) (*dto.GameImageQuota, error) {
	quota, err := s.images.GetQuota(ctx, game.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения квоты изображений", err)
	}
	return &dto.GameImageQuota{
		MaxBytes:      quota.MaxBytes,
		UsedBytes:     quota.UsedBytes,
		ReservedBytes: quota.ReservedBytes,
		MaxFileBytes:  quota.MaxFileBytes,
		MaxImages:     quota.MaxImages,
		UploadEnabled: quota.MaxBytes > 0,
	}, nil
}

func (s *ImageService) getEditableImage(ctx context.Context, player *domain.Player, game *domain.Game, imageExt string, includeDeletedUploads bool) (*domain.Image, error) {
	if imageExt == "" {
		return nil, e.NewNotFoundError("Изображение не найдено")
	}
	image, err := s.images.GetByExt(ctx, game.ID, imageExt, includeDeletedUploads)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения изображения", err)
	}
	if image == nil {
		return nil, e.NewNotFoundError("Изображение не найдено")
	}
	_, hiddenBy, err := s.resolveEntityByID(ctx, game.ID, image.EntityType, image.EntityID)
	if err != nil {
		return nil, err
	}
	if err := ensureHiddenContentEditable(hiddenBy, player.ID); err != nil {
		return nil, err
	}
	return image, nil
}

func (s *ImageService) resolveEntityByExt(ctx context.Context, gameID int, entityType, entityExt string) (int, int, error) {
	switch entityType {
	case "char":
		entity, err := s.entities.GetCurrentGameCharByExt(ctx, gameID, entityExt)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения персонажа", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Персонаж не найден")
		}
		return entity.ID, entity.HiddenBy, nil
	case "npc":
		entity, err := s.entities.GetCurrentGameNPCByExt(ctx, gameID, entityExt)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения персонажа", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Персонаж не найден")
		}
		return entity.ID, entity.HiddenBy, nil
	case "location":
		entity, err := s.entities.GetCurrentGameLocationByExt(ctx, gameID, entityExt)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения места", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Место не найдено")
		}
		return entity.ID, entity.HiddenBy, nil
	default:
		return 0, 0, e.NewFieldValidationError(map[string]string{"entityType": "Неизвестный тип сущности"})
	}
}

func (s *ImageService) resolveEntityByID(ctx context.Context, gameID int, entityType string, entityID int) (int, int, error) {
	switch entityType {
	case "char":
		entity, err := s.entities.GetCurrentGameCharByID(ctx, gameID, entityID)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения персонажа", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Персонаж не найден")
		}
		return entity.ID, entity.HiddenBy, nil
	case "npc":
		entity, err := s.entities.GetCurrentGameNPCByID(ctx, gameID, entityID)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения персонажа", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Персонаж не найден")
		}
		return entity.ID, entity.HiddenBy, nil
	case "location":
		entity, err := s.entities.GetCurrentGameLocationByID(ctx, gameID, entityID)
		if err != nil {
			return 0, 0, e.NewInternalError("Ошибка получения места", err)
		}
		if entity == nil {
			return 0, 0, e.NewNotFoundError("Место не найдено")
		}
		return entity.ID, entity.HiddenBy, nil
	default:
		return 0, 0, e.NewNotFoundError("Сущность изображения не найдена")
	}
}

func validateExternalImageURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", e.NewFieldValidationError(map[string]string{"url": "Введите ссылку на изображение"})
	}
	if validation.CharacterCount(rawURL) > externalImageURLMaxLength {
		return "", e.NewFieldValidationError(map[string]string{"url": "Ссылка не может быть длиннее 2048 символов"})
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return "", e.NewFieldValidationError(map[string]string{"url": "Введите абсолютную HTTPS-ссылку"})
	}
	hostname := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if hostname == "localhost" || strings.HasSuffix(hostname, ".localhost") {
		return "", e.NewFieldValidationError(map[string]string{"url": "Локальные адреса недоступны"})
	}
	if ip := net.ParseIP(hostname); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
		return "", e.NewFieldValidationError(map[string]string{"url": "Локальные адреса недоступны"})
	}
	parsed.Fragment = ""
	return parsed.String(), nil
}

func (s *ImageService) imageToInfo(image *domain.Image) dto.ImageInfo {
	imageURL, thumbnailURL := image.ExternalURL, image.ExternalURL
	if image.SourceType == domain.ImageSourceUploaded && s.storage != nil {
		imageURL = s.storage.PublicURL(image.StorageKey)
		thumbnailURL = s.storage.PublicURL(image.ThumbKey)
	}
	return dto.ImageInfo{
		ExtID:        image.ExtID,
		URL:          imageURL,
		ThumbnailURL: thumbnailURL,
		Width:        image.Width,
		Height:       image.Height,
		IsMain:       image.IsMain,
		SourceType:   string(image.SourceType),
		Created:      image.Created,
	}
}

func randomImageExt() (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}
