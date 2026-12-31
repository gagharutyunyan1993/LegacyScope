// Command fuzz runs all fuzz targets of the module, one after the other, and
// keeps what is needed to repeat a failure. It fails if a target finds an error,
// and also if any target was not really tested. Run it in the directory backend:
//
//	go run ./tools/fuzz -out ../build/fuzz
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "fuzz: %v\n", err)
		os.Exit(1)
	}
}

func start(ctx context.Context, args []string, out, messages io.Writer) error {
	flags := flag.NewFlagSet("fuzz", flag.ContinueOnError)
	flags.SetOutput(messages)
	r := runner{out: out, command: command}
	flags.DurationVar(&r.budget, "time", time.Minute, "time for each target, in whole seconds")
	flags.DurationVar(&r.limit, "limit", 85*time.Minute, "time after which no other target begins")
	flags.IntVar(&r.parallel, "parallel", min(4, runtime.NumCPU()), "processes that test one target")
	flags.IntVar(&r.shards, "shards", 1, "number of independent groups of targets")
	flags.IntVar(&r.shard, "shard", 0, "zero-based group to run after full discovery")
	flags.StringVar(&r.results, "out", "", "new or empty directory for the summary, the logs and the inputs that failed")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if r.budget < time.Second || r.budget%time.Second != 0 || r.parallel < 1 || r.results == "" {
		return errors.New("-out is required, -time needs whole seconds, and -parallel at least 1")
	}
	if r.shards < 1 || r.shard < 0 || r.shard >= r.shards {
		return errors.New("-shards must be positive and -shard must be between 0 and -shards minus one")
	}
	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	for _, pattern := range patterns {
		if err := checkPattern(pattern); err != nil {
			return err
		}
	}
	return r.run(ctx, patterns)
}

// command runs Go, and stops it with all processes that it has started if the
// context ends.
func command(ctx context.Context, out io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stdout, cmd.Stderr = out, out
	stopWithChildren(cmd)
	cmd.WaitDelay = 10 * time.Second
	return cmd.Run()
}
