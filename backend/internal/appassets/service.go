package appassets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"slices"

	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/kv"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	imageutil "github.com/pocket-id/pocket-id/backend/internal/utils/image"
	"github.com/pocket-id/pocket-id/backend/resources"
)

// Service keeps the file of each asset in the database rather than in memory, so every replica serves the latest upload
type Service struct {
	db         *gorm.DB
	storage    storage.FileStorage
	httpClient *http.Client
	envFiles   map[string]common.AssetFile
}

func (s *Service) GetAsset(ctx context.Context, name string) (io.ReadCloser, int64, string, error) {
	if f, ok := s.envFiles[name]; ok {
		return openEnvFile(name, f)
	}

	file, err := kv.Get(ctx, s.db, assetKeyPrefix+name)
	if err != nil {
		return nil, 0, "", fmt.Errorf("failed to load application asset '%s': %w", name, err)
	}
	if file == "" {
		return nil, 0, "", apperror.ImageNotFound()
	}

	ext := fileType(file)
	mimeType := fileMimeType(name, ext)
	if mimeType == "" {
		return nil, 0, "", fmt.Errorf("unsupported image type '%s'", ext)
	}

	reader, size, err := s.storage.Open(ctx, path.Join(applicationAssetsPath, file))
	if err != nil {
		if storage.IsNotExist(err) {
			return nil, 0, "", apperror.ImageNotFound()
		}
		return nil, 0, "", err
	}
	return reader, size, mimeType, nil
}

// GetAssetWithDefault behaves like GetAsset, but falls back to the image embedded in the binary if no custom image has been uploaded
func (s *Service) GetAssetWithDefault(ctx context.Context, name string) (f io.ReadCloser, size int64, mimeType string, err error) {
	f, size, mimeType, err = s.GetAsset(ctx, name)
	if err == nil || !apperror.IsCode(err, apperror.CodeImageNotFound) {
		return f, size, mimeType, err
	}

	return getDefaultAsset(name)
}

func getDefaultAsset(name string) (io.ReadCloser, int64, string, error) {
	// Map an image name to an image embedded in the binary
	var assetPath string
	switch name {
	case "logoLight":
		assetPath = "default-images/logoLight.svg"
	case "logoDark":
		assetPath = "default-images/logoDark.svg"
	default:
		return nil, 0, "", apperror.ImageNotFound()
	}

	file, err := resources.FS.Open(assetPath)
	if err != nil {
		return nil, 0, "", fmt.Errorf("failed to open default image '%s': %w", name, err)
	}

	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, "", fmt.Errorf("failed to get size of default image '%s': %w", name, err)
	}

	return file, stat.Size(), utils.GetImageMimeType(utils.GetFileExtension(assetPath)), nil
}

func (s *Service) UpdateAsset(ctx context.Context, file *multipart.FileHeader, assetName string) error {
	if err := s.checkChangeable(assetName); err != nil {
		return err
	}

	fileReader, err := file.Open()
	if err != nil {
		return err
	}
	defer fileReader.Close()

	return s.saveAsset(ctx, assetName, fileType(file.Filename), fileReader)
}

// UpdateAssetFromURL downloads an image and stores it like an upload
func (s *Service) UpdateAssetFromURL(ctx context.Context, rawURL string, assetName string) error {
	if err := s.checkChangeable(assetName); err != nil {
		return err
	}

	const maxSize int64 = 10 << 20
	data, fileType, err := imageutil.Download(ctx, s.httpClient, rawURL, maxSize)
	switch {
	case errors.Is(err, imageutil.ErrInvalidURL):
		return apperror.InvalidImageURL("url", err)
	case errors.Is(err, imageutil.ErrUnsupportedType):
		// Name the types the asset accepts, like an upload of the wrong type does
		return checkFileType(assetName, "")
	case errors.Is(err, imageutil.ErrSizeExceeded):
		return apperror.FileTooLarge("10 MB")
	case err != nil:
		return apperror.ImageDownloadFailed(err)
	}

	return s.saveAsset(ctx, assetName, fileType, bytes.NewReader(data))
}

func (s *Service) saveAsset(ctx context.Context, assetName, fileType string, file io.Reader) error {
	if err := checkFileType(assetName, fileType); err != nil {
		return err
	}

	strippedReader, err := imageutil.StripMetadata(file)
	if errors.Is(err, imageutil.ErrInvalidImage) {
		return apperror.InvalidImage(err)
	}
	if errors.Is(err, imageutil.ErrUnsupportedType) {
		return apperror.UnsupportedFileType("")
	}
	if err != nil {
		return err
	}

	// Nothing else ever deletes a file that isn't recorded, so a client that hangs up must not stop the upload halfway
	ctx = context.WithoutCancel(ctx)

	// Every upload gets its own file, so a concurrent upload never overwrites a file that another one is about to delete
	suffix, err := utils.GenerateRandomAlphanumericString(16)
	if err != nil {
		return err
	}
	assetFile := path.Join(assetName, suffix+"."+fileType)
	if err := s.storage.Save(ctx, path.Join(applicationAssetsPath, assetFile), strippedReader); err != nil {
		return err
	}

	// Switch to the new file before removing the previous one
	previousFile, err := s.swapFile(ctx, assetName, assetFile)
	if err != nil {
		return err
	}
	if previousFile != "" {
		return s.storage.Delete(ctx, path.Join(applicationAssetsPath, previousFile))
	}

	return nil
}

func (s *Service) DeleteAsset(ctx context.Context, assetName string) error {
	if err := s.checkChangeable(assetName); err != nil {
		return err
	}

	// Nothing else ever deletes a file that isn't recorded, so a client that hangs up must not stop the deletion halfway
	ctx = context.WithoutCancel(ctx)

	// The empty value keeps Init from copying the bundled image back on the next start
	previousFile, err := s.swapFile(ctx, assetName, "")
	if err != nil {
		return err
	}
	if previousFile == "" {
		return apperror.ImageNotFound()
	}

	return s.storage.Delete(ctx, path.Join(applicationAssetsPath, previousFile))
}

// checkChangeable rejects changes while the environment holds the configuration or sets the asset's file, since they would never be served
func (s *Service) checkChangeable(assetName string) error {
	if common.EnvConfig.UiConfigDisabled {
		return apperror.UIConfigDisabled()
	}
	if f, ok := s.envFiles[assetName]; ok {
		return apperror.AssetSetByEnv(f.Variable)
	}
	return nil
}

// swapFile records the current file of an asset and returns the previous one
// The row lock serializes concurrent uploads and deletions, so each one removes exactly the file it replaced
func (s *Service) swapFile(ctx context.Context, name, file string) (previousFile string, err error) {
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		key := assetKeyPrefix + name
		var err error
		previousFile, err = kv.Lock(ctx, tx, key)
		if err != nil {
			return err
		}
		return kv.Set(ctx, tx, key, file)
	})
	if err != nil {
		return "", fmt.Errorf("failed to record application asset '%s': %w", name, err)
	}
	return previousFile, nil
}

// checkFileType rejects files the asset can't use, since email clients only show PNG and JPEG, browsers only take SVG, PNG and ICO favicons, and home screens and chat apps all show PNG
func checkFileType(name, ext string) error {
	mimeType := fileMimeType(name, ext)
	switch {
	case name == "logoEmail" && mimeType != "image/png" && mimeType != "image/jpeg":
		return apperror.UnsupportedFileType("PNG or JPEG")
	case name == "favicon" && !slices.Contains([]string{"image/svg+xml", "image/png", "image/x-icon"}, mimeType):
		return apperror.UnsupportedFileType("SVG, PNG, or ICO")
	case name == "squareLogo" && mimeType != "image/png":
		return apperror.UnsupportedFileType("PNG")
	case mimeType == "":
		return apperror.UnsupportedFileType("")
	}
	return nil
}

// The title font is the one application file that isn't an image
func fileMimeType(name, ext string) string {
	if name == "font" {
		return utils.GetFontMimeType(ext)
	}
	return utils.GetImageMimeType(ext)
}
