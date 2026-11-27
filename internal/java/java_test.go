package java

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeJoinNeverEscapesBase(t *testing.T) {
	base := t.TempDir()
	names := []string{
		"../evil",
		"..\\evil",
		"a/../../evil",
		"/../evil",
		"zulu/bin/java",
		"./zulu/bin/java",
		"zulu/./bin/../bin/java",
	}
	for _, name := range names {
		got, err := safeJoin(base, name)
		if err != nil {
			t.Fatalf("safeJoin(%q): %v", name, err)
		}
		rel, err := filepath.Rel(base, got)
		if err != nil {
			t.Fatalf("rel(%q): %v", got, err)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			t.Fatalf("safeJoin(%q) escaped base: %q", name, got)
		}
	}
}
