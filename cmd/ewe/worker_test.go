package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chazu/ewe/internal/engine"
	"github.com/chazu/ewe/internal/syntax"
)

func TestWorkerMilestone(t *testing.T) {
	var buffer bytes.Buffer
	if status := worker("../../lang-examples/first-milestone.ewe", &buffer); status != 0 {
		t.Fatalf("worker failed: %d %s", status, &buffer)
	}
	decoder := json.NewDecoder(&buffer)
	completed := 0
	for {
		var message event
		if err := decoder.Decode(&message); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatal(err)
		}
		if message.Kind == "result" {
			completed++
			if completed < 6 && message.Result.Search != "complete" {
				t.Fatalf("query %d did not complete", completed)
			}
			if completed == 6 && message.Result.Reason != "work_limit" {
				t.Fatal("query 6 did not preserve its limited status")
			}
		}
	}
	if completed != 6 {
		t.Fatalf("worker completed %d queries", completed)
	}
}

// A dependency with no cancellation API is simulated by blocking the worker
// after it has emitted a valid answer. The supervisor must kill and reap it,
// while preserving that answer and its proof graph as an incomplete result.
func TestBlockedWorkerHelper(t *testing.T) {
	if os.Getenv("EWE_TEST_BLOCKED_WORKER") != "1" {
		return
	}
	encoder := json.NewEncoder(os.Stdout)
	span := syntax.Span{Start: syntax.Position{Filename: "snapshot.ewe", Line: 1, Column: 1}}
	graph := []engine.ProofNode{{ID: "p1", Kind: "fact", Span: span}}
	answer := engine.Answer{Bindings: map[string]string{"v": "42"}, Display: map[string]string{"v": "42"}, Proof: "p1"}
	_ = encoder.Encode(event{Kind: "ready", Count: 2})
	_ = encoder.Encode(event{Kind: "begin", Query: 1, TimeLimit: 150 * time.Millisecond})
	_ = encoder.Encode(event{Kind: "answer", Query: 1, Answer: &answer, Graph: graph, Work: 7})
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

func blockedWorker(t *testing.T) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestBlockedWorkerHelper$")
	cmd.Env = append(os.Environ(), "EWE_TEST_BLOCKED_WORKER=1")
	return cmd
}

func TestHardDeadlineKillsWorkerAndRetainsProof(t *testing.T) {
	cmd := blockedWorker(t)
	var stdout, stderr bytes.Buffer
	started := time.Now()
	status := supervise(context.Background(), cmd, &stdout, &stderr, false, true)
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("worker was not interrupted promptly: %s", elapsed)
	}
	var result output
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("bad interrupted result: %v, %s, %s", err, &stdout, &stderr)
	}
	if status != 3 || result.Result.Search != "incomplete" || result.Result.Reason != "time_limit" || len(result.Result.Answers) != 1 || len(result.Result.Graph) != 1 || !result.Result.WorkLowerBound || result.Result.Work != 7 || cmd.ProcessState == nil {
		t.Fatalf("hard interruption lost state or worker: status=%d result=%+v process=%v", status, result, cmd.ProcessState)
	}
	if !strings.Contains(stderr.String(), "queries after 1 were not run") {
		t.Fatal("unstarted queries were not reported")
	}
}

func TestCancellationKillsWorker(t *testing.T) {
	cmd := blockedWorker(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(100*time.Millisecond, cancel)
	defer timer.Stop()
	var stdout, stderr bytes.Buffer
	status := supervise(ctx, cmd, &stdout, &stderr, false, true)
	if status != 3 || cmd.ProcessState == nil {
		t.Fatalf("cancelled worker was not reaped: %d, %s", status, &stderr)
	}
	if stdout.Len() > 0 && !strings.Contains(stdout.String(), `"reason":"cancelled"`) {
		t.Fatalf("cancellation reported the wrong reason: %s", &stdout)
	}
}

func TestBuiltCLI(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "ewe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	cmd := exec.Command(binary, "run", "--json", "../../lang-examples/first-milestone.ewe")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || stderr.Len() != 0 {
		t.Fatalf("milestone run status: %v, %s", err, &stderr)
	}
	decoder := json.NewDecoder(&stdout)
	counts := []int{2, 2, 1, 3, 0, 0}
	for i, count := range counts {
		var result output
		if err := decoder.Decode(&result); err != nil {
			t.Fatal(err)
		}
		if result.Query != i+1 || len(result.Result.Answers) != count {
			t.Fatalf("query %d output mismatch: %+v", i+1, result)
		}
		if i == 2 && !strings.Contains(result.Result.Answers[0].Display["description"], "int & >=2") {
			t.Fatal("CLI hid the proposal's residual constraint")
		}
	}
	cmd = exec.Command(binary, "run", "--json", "../../lang-examples/trace/deleted-users-stay-gone.ewe")
	stdout.Reset()
	stderr.Reset()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("trace run status: %v, %s", err, &stderr)
	}
	decoder = json.NewDecoder(&stdout)
	for i, want := range []string{"", `id="00u3" removed=3 seen=4`, "", `id="00u3" removed=2 seen=3`} {
		var result output
		if err := decoder.Decode(&result); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, answer := range result.Result.Answers {
			got = append(got, fmt.Sprintf("id=%s removed=%s seen=%s", answer.Bindings["id"], answer.Bindings["removed"], answer.Bindings["seen"]))
		}
		if result.Query != i+1 || result.Result.Search != "complete" || strings.Join(got, "; ") != want {
			t.Fatalf("trace query %d: got %q, want %q", i+1, got, want)
		}
	}
	// A successful complete run has exit status zero; a completed search with
	// no answers remains distinct from an incomplete or failed evaluation.
	filename := filepath.Join(dir, "complete.ewe")
	if err := os.WriteFile(filename, []byte(`object data { public relation value(v: int); value(1) }
ask data.value(2)
`), 0644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(binary, "run", filename).CombinedOutput(); err != nil || !strings.Contains(string(output), "search: complete") || !strings.Contains(string(output), "answers: []") {
		t.Fatalf("completed empty search: %v, %s", err, output)
	}
}
