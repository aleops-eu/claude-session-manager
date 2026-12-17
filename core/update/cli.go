package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
)

// CLIAssetName is the release archive holding the CLI for a platform.
func CLIAssetName(v, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return "csm_" + v + "_" + goos + "_" + goarch + ext
}

func cliBinName(goos string) string {
	if goos == "windows" {
		return "csm.exe"
	}
	return "csm"
}

// InstallCLI verifies, downloads and swaps in the release's CLI binary at exe.
// It refuses a release that is not newer than current. A failure leaves exe
// as it was.
func InstallCLI(ctx context.Context, c *http.Client, rel Release, current, exe, goos, goarch string) error {
	if err := checkNewer(rel.Version, current); err != nil {
		return err
	}
	name := CLIAssetName(rel.Version, goos, goarch)
	sha, err := Prepare(ctx, c, rel, name, "checksums.txt")
	if err != nil {
		return err
	}
	asset, _ := rel.Asset(name)
	dir := filepath.Dir(exe)
	tmp, err := os.MkdirTemp(dir, ".csm-update-*")
	if err != nil {
		return fmt.Errorf("cannot replace %s: %s is not writable; %s: %w", exe, dir, notWritableHint(goos), err)
	}
	defer os.RemoveAll(tmp)

	archive := filepath.Join(tmp, name)
	if err := DownloadTo(ctx, c, asset.URL, archive, MaxAsset, sha); err != nil {
		return err
	}
	newBin := filepath.Join(tmp, cliBinName(goos))
	if err := extractBinary(archive, newBin, cliBinName(goos)); err != nil {
		return err
	}
	if err := os.Chmod(newBin, 0o755); err != nil {
		return err
	}
	if goos != "windows" {
		return os.Rename(newBin, exe)
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("cannot replace %s; %s: %w", exe, notWritableHint(goos), err)
	}
	if err := os.Rename(newBin, exe); err != nil {
		if rerr := os.Rename(old, exe); rerr != nil {
			return errors.Join(err, fmt.Errorf("restoring old binary: %w", rerr))
		}
		return err
	}
	return nil
}

// notWritableHint tells the user how to rerun csm update with the rights to
// replace the binary.
func notWritableHint(goos string) string {
	if goos == "windows" {
		return "rerun with sufficient permissions (e.g. as administrator)"
	}
	return "rerun with sufficient permissions (e.g. sudo csm update)"
}

// CleanupOld removes the leftover exe.old of a previous Windows update.
func CleanupOld(exe string) { _ = os.Remove(exe + ".old") }

func extractBinary(archive, dst, bin string) error {
	var r io.Reader
	var closeFn func()
	if path.Ext(archive) == ".zip" {
		zr, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if f.FileInfo().Mode().IsRegular() && path.Base(f.Name) == bin {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				r, closeFn = rc, func() { rc.Close() }
				break
			}
		}
	} else {
		af, err := os.ReadFile(archive)
		if err != nil {
			return err
		}
		gz, err := gzip.NewReader(bytes.NewReader(af))
		if err != nil {
			return err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if h.Typeflag == tar.TypeReg && path.Base(h.Name) == bin {
				r = tr
				break
			}
		}
	}
	if r == nil {
		return fmt.Errorf("%s not found in archive", bin)
	}
	if closeFn != nil {
		defer closeFn()
	}
	data, err := readCapped(r, MaxAsset)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o755)
}
