// This development tool builds the isolated SDK worker from an explicitly prepared, revision-checked native SDK checkout.
// It uses a temporary module replacement and copies Gmsh beside the binary, leaving the host module and module cache untouched.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// revision is the only accepted upstream source revision for the reproducible worker artifact.
const revision = "1d2c2dca9428f5e5bd666c632c6aeca4b36e1308"

func main() {
	sdk := flag.String("sdk-dir", os.Getenv("L3DP_VOLUME3D_SDK"), "Prepared SDK checkout at the pinned revision; defaults to L3DP_VOLUME3D_SDK")
	worker := flag.String("worker-dir", "apps/lina-plugins/l3dp/geometry/worker", "Worker module directory")
	output := flag.String("output", ".runtime/geometry-worker/l3dp-geometry", "Output executable path")
	flag.Parse()
	if err := run(*sdk, *worker, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run bounds compiler subprocess lifetime while allowing every cleanup defer to finish before the entry point exits.
func run(sdk, worker, output string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	return build(ctx, sdk, worker, output)
}

// build uses ordinary Go/Cgo compiler commands; no platform shell or native dependency auto-detection fallback is involved.
func build(ctx context.Context, sdk, worker, output string) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return fmt.Errorf("the pinned SDK provides verified linker settings for macOS and Linux; Windows deployment requires upstream native support")
	}
	if sdk == "" {
		return fmt.Errorf("-sdk-dir is required; prepare the pinned SDK native dependencies first")
	}
	var err error
	if sdk, err = filepath.Abs(sdk); err != nil {
		return err
	}
	if worker, err = filepath.Abs(worker); err != nil {
		return err
	}
	if output, err = filepath.Abs(output); err != nil {
		return err
	}
	if err = verifySDK(ctx, sdk); err != nil {
		return err
	}
	mod, err := os.ReadFile(filepath.Join(worker, "module.mod"))
	if err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "l3dp-worker-build-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(temp); err != nil {
			fmt.Fprintln(os.Stderr, "remove worker build metadata:", err)
		}
	}()
	if err = stageSources(sdk, worker, temp, mod); err != nil {
		return err
	}
	if err = compileWorker(ctx, sdk, temp, output); err != nil {
		return err
	}
	return copyArtifacts(sdk, output)
}

// verifySDK rejects source drift while allowing the SDK's ignored native build artifacts.
func verifySDK(ctx context.Context, sdk string) error {
	command := exec.CommandContext(ctx, "git", "-C", sdk, "rev-parse", "HEAD")
	actual, err := command.Output()
	if err != nil || strings.TrimSpace(string(actual)) != revision {
		return fmt.Errorf("SDK checkout must be pinned to %s", revision)
	}
	dirty, err := exec.CommandContext(ctx, "git", "-C", sdk, "status", "--porcelain", "--untracked-files=no").Output()
	if err != nil || len(dirty) != 0 {
		return fmt.Errorf("SDK tracked sources must be unchanged")
	}
	gmsh, err := os.ReadFile(filepath.Join(sdk, "vendor-sdk", "include", "gmshc.h"))
	if err != nil || !strings.Contains(string(gmsh), `#define GMSH_API_VERSION "4.15.2"`) {
		return fmt.Errorf("prepared SDK requires Gmsh 4.15.2 headers")
	}
	manifold, err := os.ReadFile(filepath.Join(sdk, "vendor-manifold", "build", "include", "manifold", "version.h"))
	if err != nil {
		return fmt.Errorf("prepared SDK requires Manifold 3.3.2 headers: %w", err)
	}
	for _, define := range []string{"#define MANIFOLD_VERSION_MAJOR 3", "#define MANIFOLD_VERSION_MINOR 3", "#define MANIFOLD_VERSION_PATCH 2"} {
		if !strings.Contains(string(manifold), define) {
			return fmt.Errorf("prepared SDK requires Manifold 3.3.2 headers")
		}
	}
	return nil
}

// stageSources creates an isolated Go 1.26 module from explicitly excluded worker-tool sources.
func stageSources(sdk, worker, temp string, mod []byte) error {
	var err error
	modfile := filepath.Join(temp, "worker.mod")
	mod = append(mod, []byte("\nreplace github.com/wangle201210/volume3D => "+strconv.Quote(sdk)+"\n")...)
	if err = os.WriteFile(modfile, mod, 0600); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(worker, "*.go"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("worker Go sources are missing")
	}
	for _, source := range files {
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		data = []byte(strings.TrimPrefix(string(data), "//go:build ignore\n\n"))
		if err = os.WriteFile(filepath.Join(temp, filepath.Base(source)), data, 0600); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(temp, "go.mod"), mod, 0600); err != nil {
		return err
	}
	return nil
}

// compileWorker executes real SDK integration tests before building the single production executable.
func compileWorker(ctx context.Context, sdk, temp, output string) error {
	var err error
	modfile := filepath.Join(temp, "worker.mod")
	if err = os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	linker := "-Wl,-rpath,$ORIGIN/native"
	if runtime.GOOS == "darwin" {
		linker = "-Wl,-rpath,@executable_path/native"
	}
	command := exec.CommandContext(ctx, "go", "build", "-modfile", modfile, "-ldflags", "-extldflags="+linker, "-o", output, ".")
	command.Dir = temp
	command.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=1",
		"CGO_CFLAGS="+os.Getenv("CGO_CFLAGS")+" "+strconv.Quote("-I"+filepath.Join(sdk, "vendor-sdk", "include")),
		"CGO_LDFLAGS="+os.Getenv("CGO_LDFLAGS")+" "+strconv.Quote("-L"+filepath.Join(sdk, "vendor-sdk", "lib")))
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	test := exec.CommandContext(ctx, "go", "test", "-modfile", modfile, "-race", "-count=1", "./...")
	test.Dir = temp
	test.Env = append(command.Env, "L3DP_VOLUME3D_SDK="+sdk)
	test.Stdout, test.Stderr = os.Stdout, os.Stderr
	if err = test.Run(); err != nil {
		return fmt.Errorf("verify actual SDK worker before building: %w", err)
	}
	if err = command.Run(); err != nil {
		return fmt.Errorf("build actual volume3D worker: %w", err)
	}
	return nil
}

// copyArtifacts packages dynamic Gmsh beside the executable and preserves the upstream license notices.
func copyArtifacts(sdk, output string) error {
	libraries, err := filepath.Glob(filepath.Join(sdk, "vendor-sdk", "lib", "libgmsh*"))
	if err != nil || len(libraries) == 0 {
		return fmt.Errorf("prepared Gmsh libraries are missing")
	}
	native := filepath.Join(filepath.Dir(output), "native")
	if err = os.MkdirAll(native, 0755); err != nil {
		return err
	}
	for _, library := range libraries {
		if err = copyFile(library, filepath.Join(native, filepath.Base(library))); err != nil {
			return err
		}
	}
	for _, name := range []string{"LICENSE", "THIRD_PARTY_NOTICES.md", "NOTICE"} {
		if err = copyFile(filepath.Join(sdk, name), filepath.Join(filepath.Dir(output), "volume3D-"+name)); err != nil {
			return err
		}
	}
	if err = os.MkdirAll(filepath.Join(filepath.Dir(output), "licenses"), 0755); err != nil {
		return err
	}
	for _, name := range []string{"Gmsh-LICENSE.txt", "Manifold-Apache-2.0.txt"} {
		if err = copyFile(filepath.Join(sdk, "licenses", name), filepath.Join(filepath.Dir(output), "licenses", name)); err != nil {
			return err
		}
	}
	return nil
}

// copyFile dereferences library links so the produced artifact has no references to the development checkout.
func copyFile(source, target string) (err error) {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := in.Close(); err == nil {
			err = closeErr
		}
	}()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
	}()
	_, err = io.Copy(out, in)
	return err
}
