// Command check is the Verify step: build, vet, gofmt and test.
//
// DuckDB is linked from Release 2 (D-022), which needs CGO and a C compiler. Every build, vet and
// test runs with the build tag no_duckdb_arrow, and check sets CGO_ENABLED=1 for them.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// goTags is the build tag every build and test carries once DuckDB is linked (the Windows and
// Delve CGO linker issue of D-022).
const goTags = "-tags=no_duckdb_arrow"

func main() {
	os.Exit(run())
}

func run() int {
	steps := []struct {
		name string
		fn   func() error
	}{
		{"build", stepBuild},
		{"vet", stepVet},
		{"gofmt", stepGofmt},
		{"test", stepTest},
		{"docs", stepDocs},
	}
	failed := false
	for _, s := range steps {
		if err := s.fn(); err != nil {
			fmt.Printf("%s FAIL\n", s.name)
			fmt.Fprintln(os.Stderr, err)
			failed = true
			continue
		}
		fmt.Printf("%s PASS\n", s.name)
	}
	if failed {
		return 1
	}
	return 0
}

func stepBuild() error {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	if err := os.MkdirAll("bin", 0o755); err != nil {
		return err
	}
	if err := runCmd("go", "build", goTags, "-o", filepath.Join("bin", "xops"+ext), "./xops"); err != nil {
		return err
	}
	return runCmd("go", "build", goTags, "-o", filepath.Join("bin", "finops"+ext), "./finops")
}

func stepVet() error {
	return runCmd("go", "vet", goTags, "./...")
}

func stepGofmt() error {
	var listed []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "bin", "data", "vendor":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Windows checkouts may use CRLF; gofmt always writes LF.
		src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
		src = bytes.ReplaceAll(src, []byte("\r"), []byte("\n"))
		formatted, err := format.Source(src)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !bytes.Equal(src, formatted) {
			listed = append(listed, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(listed) > 0 {
		return fmt.Errorf("unformatted files:\n%s", strings.Join(listed, "\n"))
	}
	return nil
}

func stepTest() error {
	return runCmd("go", "test", goTags, "-p", "2", "./...")
}

func stepDocs() error {
	return runCmd("go", "run", "./scripts/doccheck")
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if name == "go" {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}
