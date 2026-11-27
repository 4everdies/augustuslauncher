//go:build !windows

package vcredist

import (
	"context"

	"github.com/4everdies/augustuslauncher/internal/download"
)

func Ensure(context.Context, string, *download.Client, download.ProgressFunc) error {
	return nil
}

func Present() bool { return true }
