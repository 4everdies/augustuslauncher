package launcher

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/4everdies/augustuslauncher/internal/pipeline"
)

func Run(ctx context.Context, spec pipeline.Result, args []string) error {
	if _, err := os.Stat(spec.JavaPath); err != nil {
		return fmt.Errorf("java binary missing: %w", err)
	}
	if _, err := os.Stat(spec.JarPath); err != nil {
		return fmt.Errorf("client jar missing: %w", err)
	}

	argv := append([]string{"-jar", spec.JarPath}, args...)
	cmd := exec.CommandContext(ctx, spec.JavaPath, argv...)
	cmd.Dir = spec.WorkDir
	cmd.Env = append(os.Environ(),
		"JAVA_HOME="+spec.JavaHome,
		"PATH="+filepath.Join(spec.JavaHome, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("OpenAugustus exited: %w", err)
	}
	return nil
}
