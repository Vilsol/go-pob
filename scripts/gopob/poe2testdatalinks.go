package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Vilsol/go-pob/scripts/gopob/internal/root"
)

// p2lVariant is one testdata link: its name, the directory under the corpus root it points at, and the file that
// says that directory is finished ("" when the directory alone is enough).
type p2lVariant struct{ name, dir, done string }

func p2lVariants(ver string) []p2lVariant {
	v := "poe2-" + ver
	return []p2lVariant{
		{"corpus-" + v, "corpus", ""},
		{"corpus-" + v + "-skillsoff", "corpus-skillsoff", ""},
		{"oracle-" + v, "oracle", "output-" + v + ".jsonl.gz"},
		{"corpus-" + v + "-config", "corpus-config", ""},
		{"oracle-" + v + "-config", "oracle-config", "output-" + v + "-config.jsonl.gz"},
		{"corpus-" + v + "-flasks", "corpus-flasks", ""},
		{"oracle-" + v + "-flasks", "oracle-flasks", "output-" + v + "-flasks.jsonl.gz"},
		{"oracle-" + v + "-fulldps", "oracle-fulldps", "full-dps-" + v + ".jsonl.gz"},
	}
}

// p2lLink links repo/testdata/<variant> to src/<dir> for every variant src has finished, and returns how many it has not.
func p2lLink(repo, src, ver string, out io.Writer) (int, error) {
	skillsOff := filepath.Join(src, "oracle", "output-poe2-"+ver+"-skillsoff.jsonl.gz")
	if _, err := os.Stat(skillsOff); err != nil {
		return 0, fmt.Errorf("%s is no PoE2 %s corpus root: %w", src, ver, err)
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return 0, fmt.Errorf("corpus root: %w", err)
	}
	missing := 0
	for _, v := range p2lVariants(ver) {
		want := filepath.Join(src, v.dir)
		if v.done != "" {
			want = filepath.Join(want, v.done)
		}
		if _, err := os.Stat(want); err != nil {
			fmt.Fprintf(out, "missing  %s: %s is not there\n", v.name, want)
			missing++
			continue
		}
		link := filepath.Join(repo, "testdata", v.name)
		if fi, err := os.Lstat(link); err == nil {
			if fi.Mode()&os.ModeSymlink == 0 {
				return missing, fmt.Errorf("%s is not a link; move it away first", link)
			}
			if err := os.Remove(link); err != nil {
				return missing, fmt.Errorf("replace %s: %w", link, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return missing, fmt.Errorf("stat %s: %w", link, err)
		}
		if err := os.Symlink(filepath.Join(src, v.dir), link); err != nil {
			return missing, fmt.Errorf("link %s: %w", link, err)
		}
		fmt.Fprintf(out, "linked   %s -> %s\n", v.name, filepath.Join(src, v.dir))
	}
	fmt.Fprintf(out, "%d variant(s) missing under %s\n", missing, src)
	return missing, nil
}

func poe2TestdataLinks(args []string) int {
	fs := flag.NewFlagSet("poe2-testdata-links", flag.ContinueOnError)
	src := fs.String("root", "~/go-pob-corpus/poe2-"+poe2CorpusVersion, "the PoE2 corpus root")
	if err := fs.Parse(args); err != nil {
		return 64
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "REFUSING: poe2-testdata-links takes no arguments, got %q\n", fs.Arg(0))
		return 64
	}
	repo, err := root.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return root.RefusalCode
	}
	if _, err := p2lLink(repo, expandUser(*src), poe2CorpusVersion, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "REFUSING: "+err.Error())
		return root.RefusalCode
	}
	return 0
}
