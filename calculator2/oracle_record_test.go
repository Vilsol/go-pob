package calculator2

import (
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"
)

// recordPoE2Oracle writes got over the committed oracle fixture at path when POE2_ORACLE_RECORD=true, so the
// oracle-is-current tests re-record what they check after a pin bump.
func recordPoE2Oracle(t *testing.T, path string, got []byte) bool {
	t.Helper()
	if os.Getenv("POE2_ORACLE_RECORD") != "true" {
		return false
	}
	if strings.HasSuffix(path, ".gz") {
		var b bytes.Buffer
		zw, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := zw.Write(got); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		got = b.Bytes()
	}
	if err := os.WriteFile(path, got, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %s", path)
	return true
}
