package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckMilestone(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"check", "../../lang-examples/first-milestone.ewe"}, &stdout, &stderr)
	if status != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "1 protocols, 2 objects, 6 queries (queries not evaluated)") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, &stdout, &stderr)
	}
}

func TestCheckTraceExample(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"check", "../../lang-examples/trace/deleted-users-stay-gone.ewe"}, &stdout, &stderr)
	if status != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "1 protocols, 2 objects, 4 queries") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, &stdout, &stderr)
	}
}

func TestCheckErrors(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "invalid.ewe")
	if err := os.WriteFile(filename, []byte("ask unknown.r()\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args    []string
		status  int
		message string
	}{
		{nil, 2, "usage: ewe check"},
		{[]string{"unknown-command", filename}, 2, "usage: ewe check"},
		{[]string{"check", filepath.Join(dir, "missing.ewe")}, 1, "missing.ewe"},
		{[]string{"check", filename}, 1, "invalid.ewe:1:5: unknown object unknown"},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		status := run(tc.args, &stdout, &stderr)
		if status != tc.status || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.message) {
			t.Fatalf("args=%v status=%d stdout=%q stderr=%q", tc.args, status, &stdout, &stderr)
		}
	}
}
