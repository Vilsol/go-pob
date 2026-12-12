package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func p2lTouch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPoE2TestdataLinksLinksOnlyFinishedVariants(t *testing.T) {
	repo, src := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, "testdata"), 0o750); err != nil {
		t.Fatal(err)
	}
	p2lTouch(t, filepath.Join(src, "oracle", "output-poe2-9.9-skillsoff.jsonl.gz"))
	p2lTouch(t, filepath.Join(src, "oracle", "output-poe2-9.9.jsonl.gz"))
	p2lTouch(t, filepath.Join(src, "corpus", "a.xml"))
	p2lTouch(t, filepath.Join(src, "corpus-skillsoff", "a.xml"))
	p2lTouch(t, filepath.Join(src, "corpus-config", "a.xml"))
	// an oracle directory the dumper has not finished
	if err := os.Mkdir(filepath.Join(src, "oracle-config"), 0o750); err != nil {
		t.Fatal(err)
	}
	// a stale link is replaced
	if err := os.Symlink(t.TempDir(), filepath.Join(repo, "testdata", "corpus-poe2-9.9")); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	missing, err := p2lLink(repo, src, "9.9", &out)
	if err != nil {
		t.Fatal(err)
	}
	if missing != 4 {
		t.Errorf("missing = %d, want 4 (config oracle unfinished, no flasks, no full dps)\n%s", missing, out.String())
	}
	for name, dir := range map[string]string{
		"corpus-poe2-9.9": "corpus", "corpus-poe2-9.9-skillsoff": "corpus-skillsoff",
		"oracle-poe2-9.9": "oracle", "corpus-poe2-9.9-config": "corpus-config",
	} {
		got, err := os.Readlink(filepath.Join(repo, "testdata", name))
		if err != nil || got != filepath.Join(src, dir) {
			t.Errorf("%s -> %q (%v), want %s", name, got, err, filepath.Join(src, dir))
		}
	}
	for _, name := range []string{"oracle-poe2-9.9-config", "corpus-poe2-9.9-flasks", "oracle-poe2-9.9-flasks", "oracle-poe2-9.9-fulldps"} {
		if _, err := os.Lstat(filepath.Join(repo, "testdata", name)); err == nil {
			t.Errorf("%s was linked to an unfinished variant", name)
		}
	}
}

func TestPoE2TestdataLinksRefuses(t *testing.T) {
	repo, src := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "testdata", "corpus-poe2-9.9"), 0o750); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if _, err := p2lLink(repo, src, "9.9", &out); err == nil {
		t.Error("a root with no skills-off oracle was linked")
	}
	p2lTouch(t, filepath.Join(src, "oracle", "output-poe2-9.9-skillsoff.jsonl.gz"))
	p2lTouch(t, filepath.Join(src, "corpus", "a.xml"))
	if _, err := p2lLink(repo, src, "9.9", &out); err == nil || !strings.Contains(err.Error(), "not a link") {
		t.Errorf("a real testdata directory was replaced: %v", err)
	}
}
