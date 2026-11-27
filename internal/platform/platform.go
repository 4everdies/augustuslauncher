package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type OS string

const (
	Windows OS = "windows"
	Linux   OS = "linux"
)

type Arch string

const (
	AMD64 Arch = "amd64"
	ARM64 Arch = "arm64"
)

func Current() (OS, Arch, error) {
	var o OS
	switch runtime.GOOS {
	case "windows":
		o = Windows
	case "linux":
		o = Linux
	default:
		return "", "", fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	var a Arch
	switch runtime.GOARCH {
	case "amd64":
		a = AMD64
	case "arm64":
		a = ARM64
	default:
		return "", "", fmt.Errorf("unsupported architecture: %s", runtime.GOARCH)
	}
	return o, a, nil
}

func DataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", fmt.Errorf("LOCALAPPDATA is not set")
		}
		return filepath.Join(base, "OpenAugustusLoader"), nil
	case "linux":
		base := os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("resolve home directory: %w", err)
			}
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "open-augustus-loader"), nil
	default:
		return "", fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
}
