package pipeline

import (
	"archive/zip"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateJar(t *testing.T) {
	dir := t.TempDir()

	good := filepath.Join(dir, "good.jar")
	writeJar(t, good, true)
	if err := validateJar(good); err != nil {
		t.Fatalf("good jar rejected: %v", err)
	}

	noManifest := filepath.Join(dir, "no-manifest.jar")
	writeJar(t, noManifest, false)
	if err := validateJar(noManifest); err == nil {
		t.Fatal("jar without manifest accepted")
	}

	tiny := filepath.Join(dir, "tiny.jar")
	if err := os.WriteFile(tiny, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateJar(tiny); err == nil {
		t.Fatal("tiny jar accepted")
	}
}

func writeJar(t *testing.T, path string, manifest bool) {
	t.Helper()

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	if manifest {
		w, err := zw.Create("META-INF/MANIFEST.MF")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("Manifest-Version: 1.0\nMain-Class: test\n")); err != nil {
			t.Fatal(err)
		}
	}

	padding := make([]byte, 1<<20)
	if _, err := rand.Read(padding); err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create("padding.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(padding); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
