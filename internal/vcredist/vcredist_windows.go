//go:build windows

package vcredist

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/4everdies/augustuslauncher/internal/download"
	"golang.org/x/sys/windows"
)

const (
	URL    = "https://github.com/abbodi1406/vcredist/releases/download/v0.107.0/VisualCppRedist_AIO_x86_x64.exe"
	SHA256 = "1990ebb978d80b7a2abdd76fa6562f5969e39b775dc4a846ca9398a354d27b6b"
)

func Ensure(ctx context.Context, baseDir string, client *download.Client, progress download.ProgressFunc) error {
	if Present() {
		return nil
	}

	exe := filepath.Join(baseDir, "VisualCppRedist_AIO_x86_x64.exe")
	needDownload := true
	if _, err := os.Stat(exe); err == nil {
		if sum, err := download.SHA256File(exe); err == nil && strings.EqualFold(sum, SHA256) {
			needDownload = false
		}
	}
	if needDownload {
		if err := client.Fetch(ctx, URL, exe, SHA256, progress); err != nil {
			return fmt.Errorf("download Visual C++ Redistributable AIO: %w", err)
		}
	}

	if err := install(ctx, exe); err != nil {
		return fmt.Errorf("install Visual C++ Redistributable AIO: %w", err)
	}
	if !Present() {
		return errors.New("VC++ runtime DLLs are still missing after installation")
	}
	return nil
}

func Present() bool {
	system32 := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if os.Getenv("SystemRoot") == "" {
		system32 = `C:\Windows\System32`
	}
	required := []string{"vcruntime140.dll", "vcruntime140_1.dll", "msvcp140.dll"}
	for _, dll := range required {
		if _, err := os.Stat(filepath.Join(system32, dll)); err != nil {
			return false
		}
	}
	return true
}

func install(ctx context.Context, exe string) error {
	if isAdmin() {
		return run(ctx, exe, "/ai", "/gm2")
	}
	return runElevated(ctx, exe)
}

func isAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.GetCurrentProcessToken()
	member, err := token.IsMember(sid)
	if err != nil {
		return false
	}
	return member
}

func run(ctx context.Context, exe string, args ...string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return interpret(err, out)
}

func runElevated(ctx context.Context, exe string) error {
	script := fmt.Sprintf(
		`$p = Start-Process -FilePath %q -ArgumentList '/ai','/gm2' -Verb RunAs -PassThru -Wait; exit $p.ExitCode`,
		exe,
	)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return interpret(err, out)
}

func interpret(err error, out []byte) error {
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code == 0 || code == 3010 {
			return nil
		}
		return fmt.Errorf("installer exited with %d: %s", code, tail(out))
	}
	return err
}

func tail(b []byte) string {
	s := string(b)
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}
