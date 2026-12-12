package main

import (
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const p2cUsage = "usage: poe2-corpus <pob2-dir> <repo-root> <characters.zip | xml-root> <out-root> <version>  (env JOBS, LIMIT, BATCH, LUAJIT; an xml-root holds corpus/ and corpus-skillsoff/ of an earlier run, re-dumped as they are, EVERY=k keeps every k-th build, BATCH=n dumps n builds per process)"

var p2cConvertHeader = []string{"character", "ok", "stage", "error", "groups", "guess", "guessSkill", "guessDPS",
	"pick", "pickSkill", "pickDPS", "sweepErrors", "timeless", "secs"}

var p2cDigits = regexp.MustCompile(`[0-9]+`)

func p2cRefuse(code int, format string, args ...any) int {
	fmt.Fprintf(os.Stderr, "poe2-corpus: REFUSING: "+format+"\n", args...)
	return code
}

func p2cSha256File(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // an operator-supplied path
	if err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func p2cExtract(zipPath, dir string, limit int) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("extract %s: %w", zipPath, err)
	}
	defer func() { _ = zr.Close() }()
	files := map[string]*zip.File{}
	var names []string
	for _, f := range zr.File {
		base := filepath.Base(f.Name)
		if f.FileInfo().IsDir() || !strings.HasSuffix(base, ".json") || base != f.Name {
			continue
		}
		n := strings.TrimSuffix(base, ".json")
		files[n] = f
		names = append(names, n)
	}
	sort.Strings(names)
	if limit > 0 && limit < len(names) {
		names = names[:limit]
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // an operator-supplied output root
		return nil, fmt.Errorf("extract %s: %w", zipPath, err)
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(dir, n+".json")); err == nil { //nolint:gosec // an operator-supplied output root
			continue
		}
		rc, err := files[n].Open()
		if err != nil {
			return nil, fmt.Errorf("extract %s: %w", zipPath, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("extract %s: %w", zipPath, err)
		}
		if err := os.WriteFile(filepath.Join(dir, n+".json"), b, 0o600); err != nil { //nolint:gosec // inside the operator-supplied output root
			return nil, fmt.Errorf("extract %s: %w", zipPath, err)
		}
	}
	return names, nil
}

type p2cRunner struct {
	pob, luajit, machine, nice, memMax string
	env                                []string
}

// p2cSliceOf names the innermost user-manager slice of a /proc/self/cgroup line, so a job scope stays under the
// caller's memory and CPU limits instead of landing in the default slice; "" outside a user manager
func p2cSliceOf(cgroup string) string {
	line := strings.TrimSpace(cgroup)
	if i := strings.LastIndex(line, "\n"); i >= 0 {
		line = line[i+1:]
	}
	i := strings.Index(line, ".service/")
	if i < 0 {
		return ""
	}
	slice := ""
	for _, part := range strings.Split(line[i+len(".service/"):], "/") {
		if strings.HasSuffix(part, ".slice") {
			slice = part
		}
	}
	return slice
}

// p2cLuaEnv is the module path of a headless PoB-PoE2: POB2_LUAROCKS names the rocks tree when the checkout has none
func p2cLuaEnv(pob string) []string {
	rocks := dpEnvOr("POB2_LUAROCKS", pob+"/.luarocks")
	return append(os.Environ(),
		"LUA_PATH="+pob+"/runtime/lua/?.lua;"+pob+"/runtime/lua/?/init.lua;"+rocks+"/share/lua/5.1/?.lua;"+rocks+"/share/lua/5.1/?/init.lua;;",
		"LUA_CPATH="+rocks+"/lib/lua/5.1/?.so;;")
}

func (r p2cRunner) run(script string, args ...string) ([]byte, error) {
	quoted := make([]string, 0, len(args)+2)
	for _, a := range append([]string{r.luajit, script}, args...) {
		quoted = append(quoted, "'"+a+"'")
	}
	sh := fmt.Sprintf("ip link set lo up; cd '%s/src' && exec %s", r.pob, strings.Join(quoted, " "))
	scope := []string{"--user", "--scope", "--quiet", "-p", "MemoryMax=" + r.memMax}
	if cg, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		if s := p2cSliceOf(string(cg)); s != "" {
			scope = append(scope, "--slice="+s)
		}
	}
	cmd := exec.Command("systemd-run", append(scope, "--", //nolint:gosec,noctx // operator-supplied paths, as dump-shard
		"nice", "-n", r.nice, "setarch", r.machine, "-R", "unshare", "-rn", "--", "sh", "-c", sh)...)
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s: %w", script, err)
	}
	return out, nil
}

func p2cStamp(pob, converter, dumper string) (string, error) {
	var b strings.Builder
	for _, p := range []string{converter, dumper} {
		h, err := p2cSha256File(p)
		if err != nil {
			return "", err
		}
		b.WriteString(filepath.Base(p) + " " + h + "\n")
	}
	o, err := exec.Command("git", "-C", pob, "rev-parse", "HEAD").Output() //nolint:gosec,noctx // an operator-supplied checkout
	if err != nil {
		return "", fmt.Errorf("pin HEAD of %s: %w", pob, err)
	}
	b.WriteString("pob " + strings.TrimSpace(string(o)) + "\n")
	return b.String(), nil
}

// a row the converter wrote is final, success or a Lua error; a "process" row is the runner's own and is retried
func p2cConverted(row string) bool {
	b, err := os.ReadFile(row) //nolint:gosec // inside the operator-supplied output root
	if err != nil {
		return false
	}
	f := strings.Split(strings.TrimRight(string(b), "\n"), "\t")
	return len(f) > 2 && f[2] != "process" && strings.Count(string(b), "\n") == 1
}

func p2cParallel(names []string, jobs int, fn func(string)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, jobs)
	done := 0
	var mu sync.Mutex
	for _, n := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			fn(n)
			mu.Lock()
			done++
			if done%500 == 0 {
				fmt.Fprintf(os.Stderr, "poe2-corpus: %d/%d\n", done, len(names))
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
}

func p2cErrorKind(stage, msg string) string {
	if i := strings.Index(msg, ": "); i > 0 && strings.Contains(msg[:i], ".lua:") {
		msg = msg[i+2:]
	}
	if len(msg) > 90 {
		msg = msg[:90]
	}
	return stage + ": " + p2cDigits.ReplaceAllString(msg, "N")
}

func p2cGzip(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // inside the operator-supplied output root
	if err != nil {
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst) //nolint:gosec // inside the operator-supplied output root
	if err != nil {
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	zw, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		_ = out.Close()
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	if _, err := io.Copy(zw, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	if err := zw.Close(); err != nil {
		_ = out.Close()
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("gzip %s: %w", dst, err)
	}
	return nil
}

type p2cDumpStats struct {
	Dumped  int            `json:"dumped"`
	Missing int            `json:"missing"`
	Errors  map[string]int `json:"errors"`
	Usable  int            `json:"usable"`
}

func p2cReadDumps(dir string, names []string) p2cDumpStats {
	st := p2cDumpStats{Errors: map[string]int{}}
	for _, n := range names {
		m, reason := pyLoadJSONObject(filepath.Join(dir, n+".json"))
		if reason != "" {
			st.Missing++
			continue
		}
		st.Dumped++
		if e, ok := m["error"].(string); ok && e != "" {
			st.Errors[p2cErrorKind("dump", e)]++
			continue
		}
		if o, ok := m["output"].(map[string]any); ok {
			if life, ok := o["Life"].(json.Number); ok {
				if f, err := life.Float64(); err == nil && f > 0 {
					st.Usable++
				}
			}
		}
	}
	return st
}

func poe2Corpus(argv []string) int {
	if len(argv) != 5 {
		fmt.Fprintln(os.Stderr, p2cUsage)
		return 2
	}
	pob, here, zipPath, outRoot, version := argv[0], argv[1], argv[2], argv[3], argv[4]
	in, err := os.Stat(zipPath) //nolint:gosec // an operator-supplied path
	if err != nil {
		return p2cRefuse(2, "no character zip or xml-root at %s", zipPath)
	}
	xmlMode := in.IsDir()
	converter := filepath.Join(here, "oracle", "poe2_import.lua")
	dumper := filepath.Join(here, "oracle", "dump_build.lua")
	for _, p := range []string{filepath.Join(pob, "src", "HeadlessWrapper.lua"), converter, dumper} {
		if _, err := os.Stat(p); err != nil { //nolint:gosec // an operator-supplied path
			return p2cRefuse(2, "no %s", p)
		}
	}
	luajit := os.Getenv("LUAJIT")
	if !strings.Contains(luajit, "luajit-det") {
		return p2cRefuse(2, "LUAJIT=%q is not the deterministic build; point it at .luajit-det/bin/luajit", luajit)
	}
	jobs, limit, every := 6, 0, 1
	if v, err := strconv.Atoi(os.Getenv("JOBS")); err == nil && v > 0 {
		jobs = v
	}
	if v, err := strconv.Atoi(os.Getenv("LIMIT")); err == nil && v > 0 {
		limit = v
	}
	if v, err := strconv.Atoi(os.Getenv("EVERY")); err == nil && v > 0 {
		every = v
	}
	batch := 1
	if v, err := strconv.Atoi(os.Getenv("BATCH")); err == nil && v > 0 {
		batch = v
	}
	var names []string
	var fp p2cFingerprint
	var stamp string
	if xmlMode {
		if every > 1 && limit > 0 {
			return p2cRefuse(2, "EVERY and LIMIT both set; pick one sample")
		}
		names, err = p2cXMLNames(zipPath, every, limit)
		if err != nil {
			return p2cRefuse(2, "%v", err)
		}
		if len(names) == 0 {
			return p2cRefuse(2, "%s/corpus holds no .xml", zipPath)
		}
		if abs, _ := filepath.Abs(zipPath); p2cInside(outRoot, abs) {
			return p2cRefuse(2, "the out-root %s is inside the xml-root %s", outRoot, abs)
		}
		fp, err = p2cFingerprintOf(pob, here, zipPath, dumper, luajit, names)
		if err != nil {
			return p2cRefuse(2, "cannot fingerprint the run: %v", err)
		}
		stamp = fp.stamp()
	} else if every > 1 {
		return p2cRefuse(2, "EVERY samples an xml-root, not a character zip")
	} else if stamp, err = p2cStamp(pob, converter, dumper); err != nil {
		return p2cRefuse(2, "cannot fingerprint the converter: %v", err)
	}
	stampPath := filepath.Join(outRoot, ".poe2-corpus-stamp")
	if dpNonEmpty(outRoot) {
		old, _ := os.ReadFile(stampPath) //nolint:gosec // inside the operator-supplied output root
		if string(old) != stamp {
			return p2cRefuse(3, "%s is NOT EMPTY and was not built by this converter, dumper and pin — refusing to mix runs", outRoot)
		}
		fmt.Fprintf(os.Stderr, "poe2-corpus: resuming in %s; finished characters and dumps are kept\n", outRoot)
	} else if err := os.MkdirAll(outRoot, 0o750); err != nil { //nolint:gosec // an operator-supplied output root
		return p2cRefuse(3, "cannot create %s: %v", outRoot, err)
	} else if err := os.WriteFile(stampPath, []byte(stamp), 0o600); err != nil { //nolint:gosec // an operator-supplied output root
		return p2cRefuse(3, "cannot write %s: %v", stampPath, err)
	}
	machine := ""
	if o, err := exec.Command("uname", "-m").Output(); err == nil { //nolint:noctx // as dump-shard
		machine = strings.TrimRight(string(o), "\n")
	}
	r := p2cRunner{pob: pob, luajit: luajit, machine: machine, nice: dpEnvOr("NICE", "15"), memMax: dpEnvOr("MEMORY_MAX", "8G"),
		env: p2cLuaEnv(pob)}

	start := time.Now()
	dirs := map[string]string{}
	for _, k := range []string{"corpus", "corpus-skillsoff", "rows", "logs", "work", "dumps", "dumps-skillsoff", "oracle"} {
		dirs[k] = filepath.Join(outRoot, k)
	}
	if !xmlMode {
		names, err = p2cExtract(zipPath, filepath.Join(outRoot, "json"), limit)
		if err != nil {
			return p2cRefuse(4, "cannot extract %s: %v", zipPath, err)
		}
		if len(names) == 0 {
			return p2cRefuse(4, "%s holds no character .json at its root", zipPath)
		}
	}
	fmt.Fprintf(os.Stderr, "poe2-corpus: %d characters, %d jobs\n", len(names), jobs)
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return p2cRefuse(3, "cannot create %s: %v", d, err)
		}
	}

	var converted []string
	kinds := map[string]int{}
	timeless := 0
	if xmlMode {
		for _, n := range names {
			for _, d := range []string{"corpus", "corpus-skillsoff"} {
				if err := p2cCopyOnce(filepath.Join(zipPath, d, n+".xml"), filepath.Join(dirs[d], n+".xml")); err != nil {
					return p2cRefuse(3, "%v", err)
				}
			}
		}
		converted = names
	} else {
		jsonDir := filepath.Join(outRoot, "json")
		p2cParallel(names, jobs, func(n string) {
			row := filepath.Join(dirs["rows"], n+".tsv")
			if p2cConverted(row) {
				return
			}
			_ = os.Remove(row)
			log, err := r.run(converter, filepath.Join(jsonDir, n+".json"), filepath.Join(dirs["corpus"], n+".xml"),
				filepath.Join(dirs["corpus-skillsoff"], n+".xml"), row)
			if err != nil {
				_ = os.WriteFile(filepath.Join(dirs["logs"], n+".convert.log"), log, 0o600) //nolint:gosec // inside the output root
			}
			if _, serr := os.Stat(row); serr != nil {
				_ = os.WriteFile(row, []byte(n+"\t0\tprocess\t"+strings.ReplaceAll(fmt.Sprint(err), "\t", " ")+"\n"), 0o600) //nolint:gosec // inside the output root
			}
		})

		var tsv strings.Builder
		tsv.WriteString(strings.Join(p2cConvertHeader, "\t") + "\n")
		for _, n := range names {
			b, _ := os.ReadFile(filepath.Join(dirs["rows"], n+".tsv")) //nolint:gosec // inside the output root
			line := strings.TrimRight(string(b), "\n")
			tsv.WriteString(line + "\n")
			f := strings.Split(line, "\t")
			if len(f) > 1 && f[1] == "1" {
				converted = append(converted, n)
				if len(f) > 12 && f[12] != "" && f[12] != "0" {
					timeless++
				}
				continue
			}
			stage, msg := "process", ""
			if len(f) > 2 {
				stage = f[2]
			}
			if len(f) > 3 {
				msg = f[3]
			}
			kinds[p2cErrorKind(stage, msg)]++
		}
		if err := os.WriteFile(filepath.Join(dirs["oracle"], "convert.tsv"), []byte(tsv.String()), 0o600); err != nil {
			return p2cRefuse(3, "cannot write convert.tsv: %v", err)
		}
	}
	fmt.Fprintf(os.Stderr, "poe2-corpus: converted %d/%d in %s\n", len(converted), len(names), time.Since(start).Round(time.Second))
	if len(converted) == 0 {
		return p2cRefuse(5, "no character converted; see %s", dirs["logs"])
	}

	modes := []struct{ corpus, dumps string }{{"corpus", "dumps"}, {"corpus-skillsoff", "dumps-skillsoff"}}
	type dumpChunk struct {
		mode  int
		names []string
	}
	var chunks []dumpChunk
	for i, mode := range modes {
		var pending []string
		for _, n := range converted {
			if _, reason := pyLoadJSONObject(filepath.Join(dirs[mode.dumps], n+".json")); reason != "" {
				pending = append(pending, n)
			}
		}
		for _, c := range p2ccChunks(pending, batch) {
			chunks = append(chunks, dumpChunk{i, c})
		}
	}
	keys := make([]string, len(chunks))
	for i := range chunks {
		keys[i] = strconv.Itoa(i)
	}
	_ = os.RemoveAll(dirs["work"])
	p2cParallel(keys, jobs, func(k string) {
		i, _ := strconv.Atoi(k)
		c := chunks[i]
		mode := modes[c.mode]
		in := filepath.Join(dirs["work"], mode.dumps, c.names[0])
		if err := os.MkdirAll(in, 0o750); err != nil {
			return
		}
		for _, n := range c.names {
			_ = os.Symlink(filepath.Join(dirs[mode.corpus], n+".xml"), filepath.Join(in, n+".xml"))
		}
		if log, err := r.run(dumper, in, dirs[mode.dumps]); err != nil {
			_ = os.WriteFile(filepath.Join(dirs["logs"], c.names[0]+"."+mode.dumps+".log"), log, 0o600) //nolint:gosec // inside the output root
		}
	})
	_ = os.RemoveAll(dirs["work"])

	manifest := map[string]any{"version": version, "characters": len(names), "converted": len(converted),
		"convertFailures": kinds, "timelessCharacters": timeless, "luajit": luajit, "limit": limit}
	if xmlMode {
		fp.into(manifest)
		manifest["every"] = every
		manifest["dumpSeconds"] = int(time.Since(start).Seconds())
	}
	usable := 0
	for i, m := range modes {
		st := p2cReadDumps(dirs[m.dumps], converted)
		manifest[m.dumps] = st
		usable += st.Usable
		suffix := []string{"", "-skillsoff"}[i]
		tmp := filepath.Join(outRoot, "output"+suffix+".jsonl")
		if rc := extractOutputOracle([]string{dirs[m.dumps], tmp}); rc != 0 {
			return p2cRefuse(6, "extract-output-oracle failed on %s", dirs[m.dumps])
		}
		if err := p2cGzip(tmp, filepath.Join(dirs["oracle"], "output-"+version+suffix+".jsonl.gz")); err != nil {
			return p2cRefuse(6, "cannot gzip %s: %v", tmp, err)
		}
		_ = os.Remove(tmp) //nolint:gosec // inside the operator-supplied output root
	}
	if o, err := exec.Command("git", "-C", pob, "rev-parse", "HEAD").Output(); err == nil { //nolint:gosec,noctx // an operator-supplied checkout
		manifest["pobHead"] = strings.TrimSpace(string(o))
	}
	hashed := map[string]string{"dumperSha256": dumper}
	if !xmlMode {
		hashed["converterSha256"], hashed["zipSha256"] = converter, zipPath
		hashed["pinRecordSha256"] = filepath.Join(here, "scripts", "pob_pin_poe2.json")
	}
	for k, p := range hashed {
		if h, err := p2cSha256File(p); err == nil {
			manifest[k] = h
		}
	}
	b, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(dirs["oracle"], "MANIFEST.json"), append(b, '\n'), 0o600); err != nil {
		return p2cRefuse(3, "cannot write the manifest: %v", err)
	}
	w := bufio.NewWriter(os.Stdout)
	_, _ = w.Write(append(b, '\n'))
	_ = w.Flush()
	if usable == 0 {
		return p2cRefuse(6, "no dump is usable (no Life > 0); the pin did not calculate, see the errors above and %s", dirs["logs"])
	}
	fmt.Fprintf(os.Stderr, "poe2-corpus: done in %s\n", time.Since(start).Round(time.Second))
	return 0
}

// p2cXMLNames lists the builds of an xml-root by file name, every k-th or the first limit of them, each of which must
// have its skills-off twin
func p2cXMLNames(root string, every, limit int) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "corpus"))
	if err != nil {
		return nil, fmt.Errorf("xml-root: %w", err)
	}
	var all []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".xml") {
			all = append(all, strings.TrimSuffix(e.Name(), ".xml"))
		}
	}
	sort.Strings(all)
	var names []string
	for i, n := range all {
		if (i+1)%every == 0 {
			names = append(names, n)
		}
	}
	if limit > 0 && limit < len(names) {
		names = names[:limit]
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(root, "corpus-skillsoff", n+".xml")); err != nil { //nolint:gosec // an operator-supplied xml-root
			return nil, fmt.Errorf("xml-root: %s has no skills-off twin: %w", n, err)
		}
	}
	return names, nil
}

// p2cInside reports whether path is dir or lies below it
func p2cInside(path, dir string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, abs)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

func p2cCopyOnce(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	b, err := os.ReadFile(src) //nolint:gosec // an operator-supplied xml-root
	if err != nil {
		return fmt.Errorf("copy %s: %w", src, err)
	}
	if err := os.WriteFile(dst, b, 0o600); err != nil { //nolint:gosec // inside the operator-supplied output root
		return fmt.Errorf("copy %s: %w", src, err)
	}
	return nil
}

// p2cFingerprint is what an xml-root dump depends on: the dumper, the pin, the LuaJIT build, the Lua rocks and the
// input set; a resumed run with any of them changed refuses. The tool's own hash goes to the manifest only, so a
// change to how builds are scheduled can resume a root.
type p2cFingerprint struct {
	tool, dumper, luajit, luaUtf8, rocks, pob, input, source, sourcePob string
	pobDirty                                                            bool
	builds                                                              int
}

func p2cFingerprintOf(pob, here, root, dumper, luajit string, names []string) (p2cFingerprint, error) {
	var fp p2cFingerprint
	var err error
	if fp.tool, err = p2cSha256File(filepath.Join(here, "scripts", "gopob", "poe2corpus.go")); err != nil {
		return fp, err
	}
	if fp.dumper, err = p2cSha256File(dumper); err != nil {
		return fp, err
	}
	if fp.luajit, err = p2cSha256File(luajit); err != nil {
		return fp, err
	}
	fp.rocks = dpEnvOr("POB2_LUAROCKS", pob+"/.luarocks")
	if fp.luaUtf8, err = p2cSha256File(filepath.Join(fp.rocks, "lib", "lua", "5.1", "lua-utf8.so")); err != nil {
		return fp, fmt.Errorf("%w; the pin has no Lua rocks: bootstrap it or set POB2_LUAROCKS", err)
	}
	o, err := exec.Command("git", "-C", pob, "rev-parse", "HEAD").Output() //nolint:gosec,noctx // an operator-supplied checkout
	if err != nil {
		return fp, fmt.Errorf("pin HEAD of %s: %w", pob, err)
	}
	fp.pob = strings.TrimSpace(string(o))
	fp.pobDirty = exec.Command("git", "-C", pob, "diff", "--quiet", "HEAD").Run() != nil //nolint:gosec,noctx // an operator-supplied checkout
	h := sha256.New()
	for _, n := range names {
		for _, d := range []string{"corpus", "corpus-skillsoff"} {
			s, err := p2cSha256File(filepath.Join(root, d, n+".xml"))
			if err != nil {
				return fp, err
			}
			fmt.Fprintf(h, "%s/%s.xml %s\n", d, n, s)
		}
	}
	fp.input, fp.builds = hex.EncodeToString(h.Sum(nil)), len(names)
	fp.source, _ = filepath.Abs(root)
	if m, reason := pyLoadJSONObject(filepath.Join(root, "oracle", "MANIFEST.json")); reason == "" {
		fp.sourcePob, _ = m["pobHead"].(string)
	}
	return fp, nil
}

func (fp p2cFingerprint) stamp() string {
	return fmt.Sprintf("mode xml-root\ndump_build.lua %s\nluajit %s\nlua-utf8.so %s\npob %s dirty=%t\ninput %s %d builds\n",
		fp.dumper, fp.luajit, fp.luaUtf8, fp.pob, fp.pobDirty, fp.input, fp.builds)
}

func (fp p2cFingerprint) into(m map[string]any) {
	m["mode"], m["source"], m["sourcePobHead"] = "xml-root", fp.source, fp.sourcePob
	m["toolSha256"], m["luajitSha256"], m["luaUtf8Sha256"], m["luarocks"] = fp.tool, fp.luajit, fp.luaUtf8, fp.rocks
	m["pobDirty"], m["inputSha256"] = fp.pobDirty, fp.input
}
