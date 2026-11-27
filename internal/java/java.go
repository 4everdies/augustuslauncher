package java

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/4everdies/augustuslauncher/internal/download"
)

const (
	bellSoftJDK8URL = "https://download.bell-sw.com/java/8u422+6/bellsoft-jdk8u422+6-windows-amd64.zip"
	azulJDK8URL     = "https://cdn.azul.com/zulu/bin/zulu8.98.0.201-ca-jdk8.0.514-linux_x64.tar.gz"
)

func Ensure(ctx context.Context, baseDir string, client *download.Client, progress download.ProgressFunc) (javaBin, javaHome string, err error) {
	jdkDir := filepath.Join(baseDir, "jdk8")
	javaBin = filepath.Join(jdkDir, "bin", "java")
	if runtime.GOOS == "windows" {
		javaBin += ".exe"
	}

	if isJava8(javaBin) {
		return javaBin, jdkDir, nil
	}

	archive := filepath.Join(baseDir, "jdk8-archive")
	switch runtime.GOOS {
	case "windows":
		archive += ".zip"
		if err := client.Fetch(ctx, bellSoftJDK8URL, archive, "", progress); err != nil {
			return "", "", fmt.Errorf("download BellSoft Liberica JDK 8: %w", err)
		}
		if err := extractZip(archive, jdkDir); err != nil {
			return "", "", fmt.Errorf("extract Liberica JDK 8: %w", err)
		}
	case "linux":
		archive += ".tar.gz"
		if err := client.Fetch(ctx, azulJDK8URL, archive, "", progress); err != nil {
			return "", "", fmt.Errorf("download Azul Zulu JDK 8: %w", err)
		}
		if err := extractTarGz(archive, jdkDir); err != nil {
			return "", "", fmt.Errorf("extract Zulu JDK 8: %w", err)
		}
	default:
		return "", "", fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
	_ = os.Remove(archive)

	if !isJava8(javaBin) {
		return "", "", fmt.Errorf("JDK 8 was installed but %s is missing or is not Java 8", javaBin)
	}
	return javaBin, jdkDir, nil
}

func isJava8(javaBin string) bool {
	if _, err := os.Stat(javaBin); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, javaBin, "-version").CombinedOutput()
	if err != nil {
		return false
	}
	s := string(out)
	return strings.Contains(s, `"1.8.`) || strings.Contains(s, "1.8.0")
}

func extractZip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	tmp := dest + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}

	for _, f := range r.File {
		target, err := safeJoin(tmp, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return flattenRoot(tmp, dest)
}

func extractTarGz(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	tmp := dest + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(tmp, hdr.Name)
		if err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode)
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return fmt.Errorf("recreate symlink %s: %w", hdr.Name, err)
			}
		}
	}
	return flattenRoot(tmp, dest)
}

func flattenRoot(tmp, dest string) error {
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	root := tmp
	if len(entries) == 1 && entries[0].IsDir() {
		root = filepath.Join(tmp, entries[0].Name())
	}

	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.Rename(root, dest); err != nil {
		return err
	}
	if root != tmp {
		_ = os.RemoveAll(tmp)
	}
	return nil
}

func safeJoin(base, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	clean := path.Clean("/" + name)
	if clean == "/" {
		return base, nil
	}
	target := filepath.Join(base, filepath.FromSlash(strings.TrimPrefix(clean, "/")))

	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe archive path: %s", name)
	}
	return target, nil
}
