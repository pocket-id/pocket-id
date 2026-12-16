package bootstrap

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// Everything a database of an earlier major version needs before this one can use it lives in a separate program, github.com/pocket-id/upgrade
// This file is the only upgrade code in Pocket ID: when it finds such a database it takes that program from a file next to the Pocket ID binary or downloads it, and runs it only if it is the exact file pinned below

const (
	upgradeToolVersion = "v3.12.0"

	// upgradeToolMaxSize is far above the size of a released file, and a download cut off by it fails the checksum
	upgradeToolMaxSize = 128 << 20

	// legacyMigrationsTable is the version table of golang-migrate, which the upgrade tool drops when it is done
	legacyMigrationsTable = "schema_migrations"
)

// upgradeToolChecksums holds the SHA-256 checksum of each released gzipped binary of upgradeToolVersion, keyed by GOOS/GOARCH
var upgradeToolChecksums = map[string]string{
	"darwin/amd64":  "990fa9a77065660dae1d41fa2fd1452c3c9033a63c25e52a98f938696dd29c97",
	"darwin/arm64":  "dca10a3df0dcd775c1b23c2363aa98ac4a6485289f9c72c9e2efe4c8f2731370",
	"freebsd/amd64": "26336d83496d2f496aa76516f3e0f440f71296fcd3f96fb5b179b45a4f31079a",
	"freebsd/arm64": "6835a8a55c5749d45961c05a7adfefa33508e889d5b4729b7019e5d707c141a5",
	"linux/amd64":   "ed5e6235364678566ac49930de890c99119a6681ca762f550915ba1345cb0864",
	"linux/arm64":   "f660f649fb98888badd2670aa31b156510a8b40cc8a3a8ecefb3100ade855488",
	"openbsd/amd64": "4fd7ed04d2f604f6aa4cf635d6cd742646523b119252d818a1e8e0f0238866a3",
	"openbsd/arm64": "04da300a2426f04f07099854835f22de413d61ca1758f05fabbb406f2c4859df",
	"windows/amd64": "d1f607744152c858887f24149ffdf80e8d21af674d15cb441806d08bb9322139",
	"windows/arm64": "9c1161a0ebc6bfbec6a1994815b34603d1669278d7ff2d1f3f98e7c708e85300",
}

// upgradeLegacyDatabase runs the upgrade tool if the database was last used by Pocket ID v1 or v2
func upgradeLegacyDatabase(ctx context.Context, sqlDb *sql.DB) error {
	// A database created by v3 never had the table, so this is the only thing a regular start does here
	legacy, err := utils.TableExists(ctx, sqlDb, common.EnvConfig.DbProvider, legacyMigrationsTable)
	if err != nil || !legacy {
		return err
	}

	// Build the download URL from compile-time values only, so nothing at runtime can point it elsewhere
	name := "pocket-id-upgrade_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	url := "https://github.com/pocket-id/upgrade/releases/download/" + upgradeToolVersion + "/" + name + ".gz"
	checksum, ok := upgradeToolChecksums[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return fmt.Errorf("the database must be upgraded by the Pocket ID upgrade tool %s, which is not released for %s/%s: build it from https://github.com/pocket-id/upgrade, run it once with the same environment and working directory as Pocket ID, then start Pocket ID again", upgradeToolVersion, runtime.GOOS, runtime.GOARCH)
	}
	// Hosts without internet access provide the tool as a file next to the Pocket ID binary
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to locate the Pocket ID binary: %w", err)
	}
	localPath := filepath.Join(filepath.Dir(executable), name+".gz")

	// Load the tool into memory from that file or from GitHub, and keep it there unless it is the pinned file
	compressed, err := os.ReadFile(localPath)
	switch {
	case err == nil:
		slog.InfoContext(ctx, "The database was last used by an earlier major version of Pocket ID, using the tool that upgrades it from next to the Pocket ID binary", slog.String("path", localPath))
		err = verifyChecksum(compressed, checksum)
		if err != nil {
			// Browsers sometimes unpack a downloaded .gz file but keep its name, so we check if it's zipped
			if !bytes.HasPrefix(compressed, []byte{0x1f, 0x8b}) {
				return fmt.Errorf("the Pocket ID upgrade tool at %s is not gzip-compressed, so it was likely unpacked after the download, for example by the browser; download %s with a tool such as curl, put it there unchanged and start Pocket ID again", localPath, url)
			}

			// The file was put there on purpose, so it is reported instead of being replaced by a download
			return fmt.Errorf("the Pocket ID upgrade tool at %s is not version %s: %w", localPath, upgradeToolVersion, err)
		}
	case errors.Is(err, fs.ErrNotExist):
		slog.InfoContext(ctx, "The database was last used by an earlier major version of Pocket ID, downloading the tool that upgrades it", slog.String("url", url))
		compressed, err = downloadVerified(ctx, url, checksum)
		if err != nil {
			return fmt.Errorf("failed to download the Pocket ID upgrade tool %s: %w; without internet access, download %s, put it at %s and start Pocket ID again", upgradeToolVersion, err, url, localPath)
		}
	default:
		return fmt.Errorf("failed to read the Pocket ID upgrade tool at %s: %w", localPath, err)
	}

	// Decompress only after the checksum matched, so no untrusted data reaches the decompressor
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return fmt.Errorf("failed to decompress the Pocket ID upgrade tool %s: %w", upgradeToolVersion, err)
	}
	binary, err := io.ReadAll(gz)
	if err != nil {
		return fmt.Errorf("failed to decompress the Pocket ID upgrade tool %s: %w", upgradeToolVersion, err)
	}

	// Run the tool from the temporary folder first, because in the image every user can write to it, whatever the cache folder's owner
	// Hardened containers often mount it noexec, so the cache folder is the fallback
	started, tempErr := runUpgradeTool(ctx, os.TempDir(), name, binary)
	if started {
		return tempErr
	}
	started, cacheErr := runUpgradeTool(ctx, common.EnvConfig.CachePath, name, binary)
	if started {
		return cacheErr
	}
	return fmt.Errorf("failed to run the Pocket ID upgrade tool %s from %s (%w) or from CACHE_PATH %s (%w); the user Pocket ID runs as must be able to write to one of them, and it must allow running programs, for example not be a noexec mount", upgradeToolVersion, os.TempDir(), tempErr, common.EnvConfig.CachePath, cacheErr)
}

// runUpgradeTool writes the verified binary to a new folder in parent that only this user can access, so what runs is what was verified, and runs it from there
// started is true once the tool ran, after which running it from another folder could apply the upgrade twice
func runUpgradeTool(ctx context.Context, parent string, name string, binary []byte) (started bool, err error) {
	// Store the binary in a folder of its own, which is removed again when the tool is done
	err = os.MkdirAll(parent, 0o700)
	if err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp(parent, "pocket-id-upgrade-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, name)
	err = os.WriteFile(path, binary, 0o700) //nolint:gosec // G306: the file must be executable
	if err != nil {
		return false, err
	}

	// Run the tool with the environment and working directory of this process, which is where it reads the same configuration from
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Start()
	if err != nil {
		return false, err
	}

	// The tool reports what went wrong itself, so running it by hand would not help
	err = cmd.Wait()
	if err != nil {
		return true, fmt.Errorf("the Pocket ID upgrade tool %s failed: %w", upgradeToolVersion, err)
	}
	return true, nil
}

// downloadVerified returns the content at the URL, but only if its SHA-256 checksum is the expected one
func downloadVerified(ctx context.Context, url string, checksum string) ([]byte, error) {
	// The URL is a constant, so this needs none of the guards the clients for admin-controlled URLs have
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected response status %q", resp.Status)
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, upgradeToolMaxSize))
	if err != nil {
		return nil, err
	}

	// Anything but the pinned file is discarded, whether the download was cut off or the release was replaced
	err = verifyChecksum(content, checksum)
	if err != nil {
		return nil, err
	}

	return content, nil
}

func verifyChecksum(content []byte, checksum string) error {
	sum := sha256.Sum256(content)
	if hex.EncodeToString(sum[:]) != checksum {
		return fmt.Errorf("it has the SHA-256 checksum %x instead of %s, and was not run", sum, checksum)
	}
	return nil
}
