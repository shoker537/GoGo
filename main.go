package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err == nil {
		return
	}
	if ctx.Err() != nil {
		os.Exit(130)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		os.Exit(exit.ExitCode())
	}
	fmt.Fprintln(os.Stderr, "gogo:", err)
	os.Exit(1)
}

func run(ctx context.Context, args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	bin := filepath.Dir(exe)
	original := filepath.Join(bin, "go-original")
	if runtime.GOOS == "windows" {
		original += ".exe"
	}
	st, err := os.Stat(original)
	if err != nil {
		return fmt.Errorf("install the SDK with scripts/install first: %w", err)
	}
	if self, e := os.Stat(exe); e == nil && os.SameFile(st, self) {
		return errors.New("go-original points to the proxy")
	}
	// go/packages locates go using the parent process PATH. Only its child
	// commands carry this marker, never the final compiler or user program.
	if os.Getenv("GOGO_DISCOVERY") == exe {
		os.Unsetenv("GOGO_DISCOVERY")
	} else if inv, ok := parseInvocation(args); ok {
		dir, err := os.MkdirTemp("", "gogo-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path := os.Getenv("PATH")
		if err = os.Setenv("PATH", bin+string(os.PathListSeparator)+path); err != nil {
			return err
		}
		args, err = inv.prepare(ctx, args, original, exe, dir)
		os.Setenv("PATH", path)
		if err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, original, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		cmd.WaitDelay = 5 * time.Second
	}
	return cmd.Run()
}
