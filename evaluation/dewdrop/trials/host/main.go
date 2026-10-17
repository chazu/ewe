package main

import (
	"encoding/json"
	"fmt"
	"github.com/rs/zerolog"
	"os"
	"strconv"
)

type M = map[string]any

func main() {
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("usage: trial-host author CATALOG ADDON | trace ID HEAD")
	}
	var out any
	var err error
	switch os.Args[1] {
	case "author":
		if len(os.Args) != 4 {
			return fmt.Errorf("author requires catalog and addon")
		}
		out, err = author(os.Args[2], os.Args[3])
	case "trace":
		if len(os.Args) != 4 {
			return fmt.Errorf("trace requires id and head")
		}
		h, e := strconv.ParseFloat(os.Args[3], 64)
		if e != nil {
			return e
		}
		out, err = traces(os.Args[2], h)
	default:
		return fmt.Errorf("unknown command")
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
