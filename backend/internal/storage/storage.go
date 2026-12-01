package storage

import (
	"context"
	"io"
	"os"
	"time"
)

var (
	TypeFileSystem = "filesystem"
	TypeS3         = "s3"
)

// FidoMetadataPrefix is the folder of the FIDO blobs that the cluster downloads, which backups leave out because the blobs can be downloaded again and FIDO's terms of use don't allow redistributing them
const FidoMetadataPrefix = "fido"

// SharedFileSystem is the FILE_BACKEND value for filesystem storage in a folder every replica mounts, such as a ReadWriteMany volume, which high-availability mode accepts
const SharedFileSystem = "shared-filesystem"

type ObjectInfo struct {
	Path    string
	Size    int64
	ModTime time.Time
}

type FileStorage interface {
	Close() error
	Save(ctx context.Context, relativePath string, data io.Reader) error
	Open(ctx context.Context, relativePath string) (io.ReadCloser, int64, error)
	OpenRange(ctx context.Context, relativePath string, offset, length int64) (io.ReadCloser, error)
	Delete(ctx context.Context, relativePath string) error
	DeleteAll(ctx context.Context, prefix string) error
	List(ctx context.Context, prefix string) ([]ObjectInfo, error)
	Walk(ctx context.Context, root string, fn func(ObjectInfo) error) error
	Type() string
}

func IsNotExist(err error) bool {
	return os.IsNotExist(err)
}
