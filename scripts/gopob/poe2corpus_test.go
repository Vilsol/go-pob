package main

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPoe2CorpusErrorKindDropsLocationAndNumbers(t *testing.T) {
	t.Parallel()
	got := p2cErrorKind("calc", "Modules/CalcSetup.lua:1743: attempt to index field 'x' (a nil value) at 12")
	if want := "calc: attempt to index field 'x' (a nil value) at N"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if a, b := p2cErrorKind("dump", "a.lua:1: boom 7"), p2cErrorKind("dump", "b.lua:99: boom 8"); a != b {
		t.Fatalf("one error shape gave two kinds: %q, %q", a, b)
	}
}

func TestPoe2CorpusExtractSortsLimitsAndSkipsNested(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	zp := filepath.Join(d, "c.zip")
	f, err := os.Create(zp)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, n := range []string{"c3.json", "c1.json", "sub/c0.json", "readme.txt", "c2.json"} {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"character":{}}`))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	out := filepath.Join(d, "json")
	got, err := p2cExtract(zp, out, 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"c1", "c2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 2 {
		t.Fatalf("extracted %d files, want 2", len(entries))
	}
}

// TestPoe2CorpusRefusesBeforeCreatingAnything: AN INSTRUMENT THAT CANNOT ANSWER MUST REFUSE, NEVER RETURN EMPTY.
func TestPoe2CorpusRefusesBeforeCreatingAnything(t *testing.T) {
	d := t.TempDir()
	here, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pob := filepath.Join(d, "pob")
	if err := os.MkdirAll(filepath.Join(pob, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pob, "src", "HeadlessWrapper.lua"), nil, 0o600)
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", pob}, args...)...).CombinedOutput(); err != nil { //nolint:gosec,noctx // a fixed git command over the test's temp dir
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	zp := filepath.Join(d, "c.zip")
	_ = os.WriteFile(zp, nil, 0o600)
	full := filepath.Join(d, "full")
	_ = os.MkdirAll(full, 0o750)
	_ = os.WriteFile(filepath.Join(full, "x"), nil, 0o600)

	cases := []struct {
		name, luajit, zip, pob, out string
		code                        int
	}{
		{"missing zip", "/x/.luajit-det/bin/luajit", filepath.Join(d, "none.zip"), pob, filepath.Join(d, "o1"), 2},
		{"no headless PoB", "/x/.luajit-det/bin/luajit", zp, d, filepath.Join(d, "o2"), 2},
		{"stock luajit", "/usr/bin/luajit", zp, pob, filepath.Join(d, "o3"), 2},
		{"non-empty out", "/x/.luajit-det/bin/luajit", zp, pob, full, 3},
	}
	for _, c := range cases {
		t.Setenv("LUAJIT", c.luajit)
		if got := poe2Corpus([]string{c.pob, here, c.zip, c.out, "poe2-1.0"}); got != c.code {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.code)
		}
		if c.out != full {
			if _, err := os.Stat(c.out); err == nil {
				t.Errorf("%s: created %s before refusing", c.name, c.out)
			}
		}
	}
	stamp, err := p2cStamp(pob, filepath.Join(here, "oracle", "poe2_import.lua"), filepath.Join(here, "oracle", "dump_build.lua"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(full, ".poe2-corpus-stamp"), []byte(stamp), 0o600)
	t.Setenv("LUAJIT", "/x/.luajit-det/bin/luajit")
	if got := poe2Corpus([]string{pob, here, zp, full, "poe2-1.0"}); got != 4 {
		t.Errorf("a stamped root resumes and reaches the (empty) zip: exit %d, want 4", got)
	}
	_ = os.WriteFile(filepath.Join(full, ".poe2-corpus-stamp"), []byte("converter other\n"), 0o600)
	if got := poe2Corpus([]string{pob, here, zp, full, "poe2-1.0"}); got != 3 {
		t.Errorf("a root stamped by another converter: exit %d, want 3", got)
	}
	if got := poe2Corpus([]string{pob}); got != 2 {
		t.Errorf("short argv: exit %d, want 2", got)
	}
}

func TestPoe2CorpusSliceOfKeepsTheInnermostUserSlice(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"0::/user.slice/user-1000.slice/user@1000.service/heavy.slice/heavy-a.slice/run-p1.scope\n": "heavy-a.slice",
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/vte-spawn-1.scope":              "app.slice",
		"0::/user.slice/user-1000.slice/session-2.scope\n":                                          "",
		"": "",
	} {
		if got := p2cSliceOf(in); got != want {
			t.Errorf("p2cSliceOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPoe2CorpusXMLNamesSamplesByNameAndNeedsTwins(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	for _, sub := range []string{"corpus", "corpus-skillsoff"} {
		_ = os.MkdirAll(filepath.Join(d, sub), 0o750)
		for _, n := range []string{"c5", "c1", "c4", "c2", "c3", "c6"} {
			_ = os.WriteFile(filepath.Join(d, sub, n+".xml"), nil, 0o600)
		}
	}
	_ = os.WriteFile(filepath.Join(d, "corpus", "notes.txt"), nil, 0o600)
	for _, c := range []struct {
		every, limit int
		want         []string
	}{{1, 0, []string{"c1", "c2", "c3", "c4", "c5", "c6"}}, {3, 0, []string{"c3", "c6"}}, {2, 0, []string{"c2", "c4", "c6"}}, {1, 2, []string{"c1", "c2"}}} {
		got, err := p2cXMLNames(d, c.every, c.limit)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("every %d limit %d: got %v, want %v", c.every, c.limit, got, c.want)
		}
	}
	_ = os.Remove(filepath.Join(d, "corpus-skillsoff", "c4.xml"))
	if _, err := p2cXMLNames(d, 2, 0); err == nil {
		t.Error("a build without its skills-off twin was accepted")
	}
	if got, err := p2cXMLNames(d, 3, 0); err != nil || !reflect.DeepEqual(got, []string{"c3", "c6"}) {
		t.Errorf("a missing twin outside the sample refused: %v %v", got, err)
	}
}

func TestPoe2CorpusInside(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		path, dir string
		want      bool
	}{{"/a/b", "/a/b", true}, {"/a/b/c", "/a/b", true}, {"/a/bc", "/a/b", false}, {"/a", "/a/b", false}, {"/x/..b", "/x", true}} {
		if got := p2cInside(c.path, c.dir); got != c.want {
			t.Errorf("p2cInside(%q, %q) = %v, want %v", c.path, c.dir, got, c.want)
		}
	}
}

// TestPoe2CorpusXMLRootRefusesBeforeCreatingAnything: the xml-root mode refuses a sample it cannot take, an out-root
// inside its source and a pin without Lua rocks, before it writes anything.
func TestPoe2CorpusXMLRootRefusesBeforeCreatingAnything(t *testing.T) {
	d := t.TempDir()
	here, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pob := filepath.Join(d, "pob")
	_ = os.MkdirAll(filepath.Join(pob, "src"), 0o750)
	_ = os.WriteFile(filepath.Join(pob, "src", "HeadlessWrapper.lua"), nil, 0o600)
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", pob}, args...)...).CombinedOutput(); err != nil { //nolint:gosec,noctx // a fixed git command over the test's temp dir
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	src := filepath.Join(d, "src")
	for _, sub := range []string{"corpus", "corpus-skillsoff"} {
		_ = os.MkdirAll(filepath.Join(src, sub), 0o750)
		_ = os.WriteFile(filepath.Join(src, sub, "c1.xml"), []byte("<PathOfBuilding2/>"), 0o600)
	}
	empty := filepath.Join(d, "empty")
	_ = os.MkdirAll(empty, 0o750)
	zp := filepath.Join(d, "c.zip")
	_ = os.WriteFile(zp, nil, 0o600)
	rocks := filepath.Join(d, "rocks")
	_ = os.MkdirAll(filepath.Join(rocks, "lib", "lua", "5.1"), 0o750)
	_ = os.WriteFile(filepath.Join(rocks, "lib", "lua", "5.1", "lua-utf8.so"), nil, 0o600)
	t.Setenv("LUAJIT", filepath.Join(d, ".luajit-det", "luajit"))
	_ = os.MkdirAll(filepath.Join(d, ".luajit-det"), 0o750)
	_ = os.WriteFile(filepath.Join(d, ".luajit-det", "luajit"), nil, 0o600)

	cases := []struct {
		name, src, out, every, limit, rocks string
	}{
		{"every and limit", src, filepath.Join(d, "o1"), "2", "1", rocks},
		{"every on a zip", zp, filepath.Join(d, "o2"), "2", "", rocks},
		{"no xml", empty, filepath.Join(d, "o3"), "", "", rocks},
		{"out inside the source", src, filepath.Join(src, "o4"), "", "", rocks},
		{"no rocks", src, filepath.Join(d, "o5"), "", "", filepath.Join(d, "none")},
	}
	for _, c := range cases {
		t.Setenv("EVERY", c.every)
		t.Setenv("LIMIT", c.limit)
		t.Setenv("POB2_LUAROCKS", c.rocks)
		if got := poe2Corpus([]string{pob, here, c.src, c.out, "poe2-x"}); got != 2 {
			t.Errorf("%s: exit %d, want 2", c.name, got)
		}
		if _, err := os.Stat(c.out); err == nil {
			t.Errorf("%s: created %s before refusing", c.name, c.out)
		}
	}

	t.Setenv("EVERY", "")
	t.Setenv("LIMIT", "")
	t.Setenv("POB2_LUAROCKS", rocks)
	full := filepath.Join(d, "full")
	_ = os.MkdirAll(full, 0o750)
	_ = os.WriteFile(filepath.Join(full, ".poe2-corpus-stamp"), []byte("mode xml-root\nother\n"), 0o600)
	if got := poe2Corpus([]string{pob, here, src, full, "poe2-x"}); got != 3 {
		t.Errorf("a root stamped by another run: exit %d, want 3", got)
	}
	fp, err := p2cFingerprintOf(pob, here, src, filepath.Join(here, "oracle", "dump_build.lua"), os.Getenv("LUAJIT"), []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "corpus", "c1.xml"), []byte("<PathOfBuilding2 changed/>"), 0o600)
	fp2, err := p2cFingerprintOf(pob, here, src, filepath.Join(here, "oracle", "dump_build.lua"), os.Getenv("LUAJIT"), []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	if fp.stamp() == fp2.stamp() {
		t.Error("an edited input XML left the stamp unchanged")
	}
}
