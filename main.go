package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/4everdies/augustuslauncher/internal/launcher"
	"github.com/4everdies/augustuslauncher/internal/pipeline"
	"github.com/4everdies/augustuslauncher/internal/ui"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	pipe, err := pipeline.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "loader:", err)
		os.Exit(1)
	}

	result, err := ui.Run(ctx, pipe)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			os.Exit(130)
		}
		fmt.Fprintln(os.Stderr, "loader:", err)
		os.Exit(1)
	}
	if result.JavaPath == "" {
		return
	}

	fmt.Println()
	fmt.Println("  starting OpenAugustus...")
	if err := launcher.Run(ctx, result, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "loader:", err)
		os.Exit(1)
	}
}
