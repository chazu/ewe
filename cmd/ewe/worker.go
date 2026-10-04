package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/chazu/ewe/internal/engine"
)

type event struct {
	Kind      string             `json:"kind"`
	Query     int                `json:"query"`
	Count     int                `json:"count,omitempty"`
	TimeLimit time.Duration      `json:"time_limit,omitempty"`
	Explain   bool               `json:"explain,omitempty"`
	Answer    *engine.Answer     `json:"answer,omitempty"`
	Graph     []engine.ProofNode `json:"graph,omitempty"`
	Work      int64              `json:"work,omitempty"`
	Result    *engine.Result     `json:"result,omitempty"`
	Error     string             `json:"error,omitempty"`
}

type output struct {
	Query  int           `json:"query"`
	Result engine.Result `json:"result"`
}

// worker loads one immutable program snapshot, then evaluates all queries in
// order. The supervising process can kill it inside a blocking public CUE call.
func worker(filename string, stdout io.Writer) int {
	encoder := json.NewEncoder(stdout)
	program, err := loadProgram(filename)
	if err != nil {
		_ = encoder.Encode(event{Kind: "error", Error: err.Error()})
		return 1
	}
	if err := engine.Validate(program); err != nil {
		_ = encoder.Encode(event{Kind: "error", Error: err.Error()})
		return 1
	}
	if err := encoder.Encode(event{Kind: "ready", Count: len(program.Queries)}); err != nil {
		return 1
	}
	for i, query := range program.Queries {
		options := engine.QueryOptions(query)
		if err := encoder.Encode(event{Kind: "begin", Query: i + 1, TimeLimit: options.TimeLimit, Explain: options.Explain}); err != nil {
			return 1
		}
		options.Notify = func(answer engine.Answer, graph []engine.ProofNode, work int64) error {
			return encoder.Encode(event{Kind: "answer", Query: i + 1, Answer: &answer, Graph: graph, Work: work})
		}
		result, err := engine.Evaluate(context.Background(), program, query, options)
		if err != nil {
			_ = encoder.Encode(event{Kind: "error", Query: i + 1, Error: err.Error()})
			return 1
		}
		if err := encoder.Encode(event{Kind: "result", Query: i + 1, Result: &result}); err != nil {
			return 1
		}
	}
	return 0
}

func evaluateFile(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("ewe run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	explain := flags.Bool("explain", false, "print supporting explanation graphs")
	jsonOutput := flags.Bool("json", false, "emit one JSON result per query, preserving CUE syntax")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: ewe run [--explain] [--json] <file.ewe>")
		return 2
	}
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cmd := exec.Command(executable, "--worker", flags.Arg(0))
	return supervise(ctx, cmd, stdout, stderr, *explain, *jsonOutput)
}

type decoded struct {
	event event
	err   error
}

func supervise(ctx context.Context, cmd *exec.Cmd, stdout, stderr io.Writer, explain, jsonOutput bool) int {
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	frames := make(chan decoded)
	stopDecoder := make(chan struct{})
	defer close(stopDecoder)
	go func() {
		decoder := json.NewDecoder(pipe)
		for {
			var message event
			err := decoder.Decode(&message)
			select {
			case frames <- decoded{event: message, err: err}:
			case <-stopDecoder:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	// Module loading is a separate phase, but it too must be interruptible.
	timer := time.NewTimer(engine.DefaultTimeLimit)
	defer timer.Stop()
	var deadline <-chan time.Time = timer.C
	var current *output
	graphs := make(map[string]engine.ProofNode)
	queryExplain := false
	status, completed, count := 0, 0, -1
	interrupt := func(reason string) int {
		_ = cmd.Process.Kill()
		_ = pipe.Close()
		_ = cmd.Wait() // reap the worker; no abandoned evaluator goroutine
		if current == nil {
			fmt.Fprintln(stderr, "CUE loading or program preparation interrupted: "+reason)
			return 3
		}
		current.Result.Search = "incomplete"
		current.Result.Reason = reason
		current.Result.WorkLowerBound = true
		current.Result.Graph = sortedGraph(graphs)
		if err := printOutput(stdout, *current, explain || queryExplain, jsonOutput); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if current.Query < count {
			fmt.Fprintf(stderr, "queries after %d were not run because the snapshot worker was interrupted\n", current.Query)
		}
		return 3
	}
	for {
		select {
		case <-ctx.Done():
			return interrupt("cancelled")
		case <-deadline:
			return interrupt("time_limit")
		case frame := <-frames:
			if frame.err != nil {
				if !errors.Is(frame.err, io.EOF) {
					_ = cmd.Process.Kill()
				}
				waitErr := cmd.Wait()
				if frame.err != io.EOF || waitErr != nil || current != nil || completed != count {
					fmt.Fprintf(stderr, "query worker failed: decode=%v exit=%v\n", frame.err, waitErr)
					return 1
				}
				return status
			}
			message := frame.event
			switch message.Kind {
			case "ready":
				count = message.Count
				timer.Stop()
				deadline = nil
			case "begin":
				timer.Reset(message.TimeLimit)
				deadline = timer.C
				current = &output{Query: message.Query, Result: engine.Result{Answers: []engine.Answer{}}}
				graphs = make(map[string]engine.ProofNode)
				queryExplain = message.Explain
			case "answer":
				if current == nil || message.Query != current.Query || message.Answer == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					fmt.Fprintln(stderr, "invalid query worker answer")
					return 1
				}
				current.Result.Answers = append(current.Result.Answers, *message.Answer)
				current.Result.Work = message.Work
				for _, node := range message.Graph {
					graphs[node.ID] = node
				}
			case "result":
				if current == nil || message.Query != current.Query || message.Result == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					fmt.Fprintln(stderr, "invalid query worker result")
					return 1
				}
				timer.Stop()
				deadline = nil
				current.Result = *message.Result
				if err := printOutput(stdout, *current, explain || queryExplain, jsonOutput); err != nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					fmt.Fprintln(stderr, err)
					return 1
				}
				if current.Result.Search == "incomplete" {
					status = 3
				}
				current = nil
				completed++
			case "error":
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				fmt.Fprintln(stderr, message.Error)
				return 1
			default:
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				fmt.Fprintln(stderr, "invalid query worker event")
				return 1
			}
		}
	}
}

func sortedGraph(nodes map[string]engine.ProofNode) []engine.ProofNode {
	var out []engine.ProofNode
	for _, node := range nodes {
		out = append(out, node)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func printOutput(writer io.Writer, result output, explain, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(writer).Encode(result)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "query %d\n", result.Query)
	if len(result.Result.Answers) == 0 {
		text.WriteString("  answers: []\n")
	}
	for _, answer := range result.Result.Answers {
		text.WriteString("  answer {\n")
		names := make([]string, 0, len(answer.Bindings))
		for name := range answer.Bindings {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value := answer.Display[name]
			if value == "" {
				value = answer.Bindings[name]
			}
			fmt.Fprintf(&text, "    %s: %s\n", name, strings.ReplaceAll(value, "\n", "\n    "))
		}
		for _, equal := range answer.Equalities {
			fmt.Fprintf(&text, "    equal: %s\n", strings.Join(equal, " = "))
		}
		fmt.Fprintf(&text, "  } // proof %s\n", answer.Proof)
	}
	fmt.Fprintf(&text, "  search: %s", result.Result.Search)
	if result.Result.Reason != "" {
		fmt.Fprintf(&text, " (%s)", result.Result.Reason)
	}
	fmt.Fprintf(&text, "; work: %d", result.Result.Work)
	if result.Result.WorkLowerBound {
		text.WriteString(" or more")
	}
	text.WriteString("\n")
	if explain {
		graph, err := json.MarshalIndent(result.Result.Graph, "  ", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(&text, "  explanation: %s\n", graph)
	}
	_, err := io.WriteString(writer, text.String())
	return err
}
