package python

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/langgenius/dify-sandbox/internal/core/runner"
	"github.com/langgenius/dify-sandbox/internal/core/runner/types"
	"github.com/langgenius/dify-sandbox/internal/static"
)

type PythonRunner struct {
	runner.TempDirRunner
}

//go:embed prescript.py
var sandbox_fs []byte

func (p *PythonRunner) Run(
	ctx context.Context,
	code string,
	timeout time.Duration,
	stdin []byte,
	preload string,
	options *types.RunnerOptions,
) (*runner.OutputCaptureResult, error) {
	configuration := static.GetDifySandboxGlobalConfigurations()

	uid, err := AcquireUID(ctx)
	if err != nil {
		return nil, fmt.Errorf("no available sandbox UID: %w", err)
	}

	bootstrapPath, err := p.InitializeEnvironment()
	if err != nil {
		ReleaseUID(uid)
		return nil, err
	}

	codeReader, codeWriter, err := os.Pipe()
	if err != nil {
		ReleaseUID(uid)
		return nil, err
	}
	preloadReader, preloadWriter, err := os.Pipe()
	if err != nil {
		codeReader.Close()
		codeWriter.Close()
		ReleaseUID(uid)
		return nil, err
	}

	outputHandler := runner.NewOutputCaptureRunner()
	outputHandler.SetTimeout(timeout)
	outputHandler.SetAfterExitHook(func() {
		codeReader.Close()
		codeWriter.Close()
		preloadReader.Close()
		preloadWriter.Close()
		ReleaseUID(uid)
	})

	// create a new process
	cmd := exec.Command(
		configuration.PythonPath,
		bootstrapPath,
		LIB_PATH,
		strconv.Itoa(uid),
		strconv.Itoa(static.SANDBOX_GROUP_ID),
		boolString(options.EnableNetwork),
	)
	cmd.Env = []string{
		// The sandbox child loads a Go c-shared library to install seccomp.
		// Disable Go runtime features that may issue housekeeping syscalls after
		// the seccomp filter is active; the prescript removes this before running
		// user code.
		"GODEBUG=decoratemappings=0,containermaxprocs=0,updatemaxprocs=0",
		// Disable glibc rseq registration; under Docker/seccomp it can fail and
		// abort Python before user code runs.
		"GLIBC_TUNABLES=glibc.pthread.rseq=0",
	}
	cmd.Dir = LIB_PATH
	cmd.ExtraFiles = []*os.File{codeReader, preloadReader}

	if configuration.Proxy.Socks5 != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("HTTPS_PROXY=%s", configuration.Proxy.Socks5))
		cmd.Env = append(cmd.Env, fmt.Sprintf("HTTP_PROXY=%s", configuration.Proxy.Socks5))
	} else if configuration.Proxy.Https != "" || configuration.Proxy.Http != "" {
		if configuration.Proxy.Https != "" {
			cmd.Env = append(cmd.Env, fmt.Sprintf("HTTPS_PROXY=%s", configuration.Proxy.Https))
		}
		if configuration.Proxy.Http != "" {
			cmd.Env = append(cmd.Env, fmt.Sprintf("HTTP_PROXY=%s", configuration.Proxy.Http))
		}
	}

	if configuration.Proxy.NoProxy != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("NO_PROXY=%s", configuration.Proxy.NoProxy))
	}

	for _, envVar := range configuration.AllowedEnvVars {
		if val := os.Getenv(envVar); val != "" {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", envVar, val))
		}
	}

	if len(configuration.AllowedSyscalls) > 0 {
		cmd.Env = append(cmd.Env,
			fmt.Sprintf("ALLOWED_SYSCALLS=%s",
				strings.Trim(strings.Join(strings.Fields(fmt.Sprint(configuration.AllowedSyscalls)), ","), "[]"),
			),
		)
	}

	go func() {
		_, _ = io.WriteString(codeWriter, code)
		codeWriter.Close()
	}()
	go func() {
		_, _ = io.WriteString(preloadWriter, preload)
		preloadWriter.Close()
	}()

	err = outputHandler.CaptureOutput(ctx, cmd)
	if err != nil {
		codeReader.Close()
		codeWriter.Close()
		preloadReader.Close()
		preloadWriter.Close()
		ReleaseUID(uid)
		return nil, err
	}

	return outputHandler.Result(), nil
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func (p *PythonRunner) InitializeEnvironment() (string, error) {
	if !checkLibAvaliable() {
		releaseLibBinary(false)
	}

	bootstrapPath := path.Join(LIB_PATH, BOOTSTRAP_NAME)
	err := os.MkdirAll(path.Dir(bootstrapPath), 0755)
	if err != nil {
		return "", err
	}
	return bootstrapPath, nil
}
