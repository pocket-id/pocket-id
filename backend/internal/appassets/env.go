package appassets

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// loadEnvFiles returns the asset files set in the environment
// A missing file or one of a type the asset can't use is a configuration error, so it stops the startup rather than the first request for it
func loadEnvFiles() (map[string]common.AssetFile, error) {
	files := common.EnvConfig.AssetFiles()
	for name, f := range files {
		if err := checkFileType(name, fileType(f.Path)); err != nil {
			return nil, fmt.Errorf("%s: %w", f.Variable, err)
		}
		info, err := os.Stat(f.Path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Variable, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("%s: %s is a directory", f.Variable, f.Path)
		}
	}
	return files, nil
}

func openEnvFile(name string, f common.AssetFile) (io.ReadCloser, int64, string, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		return nil, 0, "", fmt.Errorf("failed to open the file in %s: %w", f.Variable, err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, "", fmt.Errorf("failed to read the size of the file in %s: %w", f.Variable, err)
	}
	return file, info.Size(), fileMimeType(name, fileType(f.Path)), nil
}

func fileType(path string) string {
	return strings.ToLower(utils.GetFileExtension(path))
}
