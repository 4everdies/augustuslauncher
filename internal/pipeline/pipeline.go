package pipeline

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/4everdies/augustuslauncher/internal/download"
	"github.com/4everdies/augustuslauncher/internal/java"
	"github.com/4everdies/augustuslauncher/internal/platform"
	"github.com/4everdies/augustuslauncher/internal/vcredist"
)

const ClientURL = "https://github.com/Skid-Technology/OpenAugustus/releases/download/release/OpenAugustus-b4.23.3-Standalone.jar"

type StepID int

const (
	StepJava StepID = iota
	StepVCRedist
	StepClient
	StepLaunch
	StepCount
)

type EventKind int

const (
	EvStepStart EventKind = iota
	EvProgress
	EvStepDone
	EvLog
	EvFinished
)

type Event struct {
	Kind    EventKind
	Step    StepID
	Cur     int64
	Total   int64
	Message string
	Result  Result
	Err     error
}

type Result struct {
	JavaPath string
	JavaHome string
	JarPath  string
	WorkDir  string
}

type Pipeline struct {
	HTTP *download.Client
	Dir  string
}

func New() (*Pipeline, error) {
	dir, err := platform.DataDir()
	if err != nil {
		return nil, err
	}
	return &Pipeline{
		HTTP: download.NewClient(),
		Dir:  dir,
	}, nil
}

func (p *Pipeline) Run(ctx context.Context, ch chan<- Event) (Result, error) {
	defer close(ch)

	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return Result{}, p.fail(ctx, ch, StepJava, fmt.Errorf("create install directory: %w", err))
	}
	p.send(ctx, ch, Event{Kind: EvLog, Message: "install directory: " + p.Dir})

	p.send(ctx, ch, Event{Kind: EvStepStart, Step: StepJava, Message: "resolving JDK 8"})
	javaPath, javaHome, err := java.Ensure(ctx, p.Dir, p.HTTP, func(cur, total int64) {
		p.send(ctx, ch, Event{Kind: EvProgress, Step: StepJava, Cur: cur, Total: total})
	})
	if err != nil {
		return Result{}, p.fail(ctx, ch, StepJava, err)
	}
	p.send(ctx, ch, Event{Kind: EvStepDone, Step: StepJava, Message: "Java 8 ready"})

	if runtime.GOOS == "windows" {
		p.send(ctx, ch, Event{Kind: EvStepStart, Step: StepVCRedist, Message: "installing Visual C++ runtime"})
		if err := vcredist.Ensure(ctx, p.Dir, p.HTTP, func(cur, total int64) {
			p.send(ctx, ch, Event{Kind: EvProgress, Step: StepVCRedist, Cur: cur, Total: total})
		}); err != nil {
			return Result{}, p.fail(ctx, ch, StepVCRedist, err)
		}
		p.send(ctx, ch, Event{Kind: EvStepDone, Step: StepVCRedist, Message: "Visual C++ runtime ready"})
	} else {
		p.send(ctx, ch, Event{Kind: EvStepDone, Step: StepVCRedist, Message: "not required on linux"})
	}

	jarPath := filepath.Join(p.Dir, "OpenAugustus.jar")
	p.send(ctx, ch, Event{Kind: EvStepStart, Step: StepClient, Message: "downloading OpenAugustus b4.23.3"})
	if err := p.HTTP.Fetch(ctx, ClientURL, jarPath, "", func(cur, total int64) {
		p.send(ctx, ch, Event{Kind: EvProgress, Step: StepClient, Cur: cur, Total: total})
	}); err != nil {
		return Result{}, p.fail(ctx, ch, StepClient, err)
	}
	if err := validateJar(jarPath); err != nil {
		return Result{}, p.fail(ctx, ch, StepClient, err)
	}
	p.send(ctx, ch, Event{Kind: EvStepDone, Step: StepClient, Message: "client ready"})

	p.send(ctx, ch, Event{Kind: EvStepDone, Step: StepLaunch, Message: "starting OpenAugustus"})

	res := Result{
		JavaPath: javaPath,
		JavaHome: javaHome,
		JarPath:  jarPath,
		WorkDir:  p.Dir,
	}
	p.send(ctx, ch, Event{Kind: EvFinished, Result: res})
	return res, nil
}

func (p *Pipeline) send(ctx context.Context, ch chan<- Event, ev Event) {
	select {
	case ch <- ev:
	case <-ctx.Done():
	}
}

func (p *Pipeline) fail(ctx context.Context, ch chan<- Event, step StepID, err error) error {
	select {
	case ch <- Event{Kind: EvFinished, Step: step, Err: err}:
	case <-ctx.Done():
	}
	return err
}

func validateJar(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("client jar missing: %w", err)
	}
	if st.Size() < 1<<20 {
		return fmt.Errorf("client jar is suspiciously small: %d bytes", st.Size())
	}

	r, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("client jar is not a valid archive: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		if f.Name == "META-INF/MANIFEST.MF" {
			return nil
		}
	}
	return fmt.Errorf("client jar has no META-INF/MANIFEST.MF")
}
