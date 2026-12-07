package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// cmdInstall builds a committed taco-cli tree into the store (REFERENCE.md Install).
func cmdInstall(e *env, args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	src := fs.String("src", "", "the taco checkout (default: the last no-rev install's; under go run, this one)")
	pos, code, stop := parse(e, "install", fs, args, 0, 1)
	if stop {
		return code
	}
	want, link := "HEAD", true
	if len(pos) == 1 {
		want, link = pos[0], false
	}
	store := storeDir(e)
	if isTag(want) {
		if *src != "" {
			return usage(e, "install", "a tag is built from the module proxy, not a checkout: drop --src, or name a commit")
		}
		return installTag(e, want, store)
	}
	checkout := *src
	if checkout == "" {
		if b, err := os.ReadFile(filepath.Join(store, "src")); err == nil {
			checkout = strings.TrimSpace(string(b))
		}
	}
	if checkout == "" && rev == "dev" {
		checkout, _ = git(e.cwd, "rev-parse", "--show-toplevel")
	}
	if checkout == "" {
		return usage(e, "install", "no checkout recorded: name one with --src")
	}
	if !filepath.IsAbs(checkout) {
		checkout = filepath.Join(e.cwd, checkout)
	}
	full, err := git(checkout, "rev-parse", "--verify", "--quiet", want+"^{commit}")
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL install: %s is not a commit in %s\n", want, checkout)
		return exitFail
	}
	r := full[:12]
	bin := filepath.Join(store, r, "taco")
	if !answers(bin) {
		// A torn or empty build is built again: a store folder is never left holding a broken build.
		os.RemoveAll(filepath.Join(store, r))
		if out, err := build(checkout, full, r, store); err != nil {
			if out != "" {
				fmt.Fprintln(e.stdout, strings.TrimRight(out, "\n"))
			}
			fmt.Fprintf(e.stdout, "FAIL install: %v\n", err)
			return exitFail
		}
	}
	if link {
		// Only a linking install records the checkout: a <rev> install
		// changes nothing shared.
		if err := os.WriteFile(filepath.Join(store, "src"), []byte(checkout+"\n"), 0o644); err != nil {
			fmt.Fprintf(e.stdout, "FAIL install: record the checkout: %v\n", err)
			return exitFail
		}
		if err := linkPath(e, bin); err != nil {
			fmt.Fprintf(e.stdout, "FAIL install: %v\n", err)
			return exitFail
		}
	}
	fmt.Fprintf(e.stdout, "OK install %s path=%s\n", r, bin)
	return exitOK
}

// installTag builds a release tag into <store>/<tag>/taco by go install,
// GOBIN a temporary folder under the store renamed once its build answers, so
// no torn build is ever at the pin's path. The child go takes this
// process's environment: its proxy, sumdb and toolchain are the caller's.
func installTag(e *env, tag, store string) int {
	if !filepath.IsAbs(store) {
		// The XDG spec ignores a relative XDG_DATA_HOME, and GOBIN must be absolute.
		fmt.Fprintf(e.stdout, "FAIL install: the store %s is not an absolute path: set XDG_DATA_HOME (or HOME) absolute\n", store)
		return exitFail
	}
	if modulePath == "" {
		fmt.Fprintln(e.stdout, "FAIL install: this binary's build info names no module to install")
		return exitFail
	}
	bin := filepath.Join(store, tag, "taco")
	if !answers(bin) {
		os.RemoveAll(filepath.Join(store, tag))
		if err := os.MkdirAll(store, 0o755); err != nil {
			fmt.Fprintf(e.stdout, "FAIL install: %v\n", err)
			return exitFail
		}
		tmp, err := os.MkdirTemp(store, ".build-")
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL install: %v\n", err)
			return exitFail
		}
		defer os.RemoveAll(tmp)
		out := filepath.Join(tmp, "out")
		cmd := exec.Command("go", "install", modulePath+"/cmd/taco@"+tag)
		cmd.Dir = tmp
		cmd.Env = append(os.Environ(), "GOBIN="+out)
		if b, err := cmd.CombinedOutput(); err != nil {
			if s := strings.TrimRight(string(b), "\n"); s != "" {
				fmt.Fprintln(e.stdout, s)
			}
			fmt.Fprintf(e.stdout, "FAIL install: go install %s failed\n", tag)
			return exitFail
		}
		if !answers(filepath.Join(out, "taco")) {
			fmt.Fprintf(e.stdout, "FAIL install: the build of %s does not answer taco version\n", tag)
			return exitFail
		}
		if err := os.Rename(out, filepath.Join(store, tag)); err != nil && !answers(bin) {
			fmt.Fprintf(e.stdout, "FAIL install: %v\n", err)
			return exitFail
		}
	}
	fmt.Fprintf(e.stdout, "OK install %s path=%s\n", tag, bin)
	return exitOK
}

// answers reports whether bin is a build that starts and answers.
func answers(bin string) bool {
	if fi, err := os.Stat(bin); err != nil || fi.Size() == 0 {
		return false
	}
	cmd := exec.Command(bin, "version")
	cmd.Dir = filepath.Dir(bin)
	return cmd.Run() == nil
}

// build compiles commit full of checkout, read by git archive and never the
// working tree, into <store>/<r>/taco: ./cmd/taco where the commit has it,
// else the root. Its output is the compiler's.
func build(checkout, full, r, store string) (string, error) {
	if err := os.MkdirAll(store, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(store, ".build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	srcDir := filepath.Join(tmp, "src")
	if err := extract(checkout, full, srcDir); err != nil {
		return "", fmt.Errorf("git archive %s: %v", r, err)
	}
	out := filepath.Join(tmp, "out")
	// A commit from before main moved into cmd/taco/ builds its root (D11).
	pkg := "."
	if isFile(filepath.Join(srcDir, "cmd", "taco", "main.go")) {
		pkg = "./cmd/taco"
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-X main.rev="+r, "-o", filepath.Join(out, "taco"), pkg)
	cmd.Dir = srcDir
	// No network (REFERENCE.md Prerequisites): no toolchain download, no proxy.
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "GOWORK=off")
	if b, err := cmd.CombinedOutput(); err != nil {
		return string(b), fmt.Errorf("build %s failed", r)
	}
	if err := os.Rename(out, filepath.Join(store, r)); err != nil {
		if _, serr := os.Stat(filepath.Join(store, r, "taco")); serr != nil {
			return "", err
		}
	}
	return "", nil
}

// extract writes the tree of commit full into dir.
func extract(checkout, full, dir string) error {
	cmd := exec.Command("git", "-C", checkout, "archive", "--format=tar", full)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	tr := tar.NewReader(pipe)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cmd.Wait()
			return err
		}
		if !filepath.IsLocal(h.Name) {
			cmd.Wait()
			return fmt.Errorf("unsafe path %q", h.Name)
		}
		p := filepath.Join(dir, h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			err = writeFile(p, tr, os.FileMode(h.Mode)&0o777)
		case tar.TypeSymlink:
			if err = os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
				err = os.Symlink(h.Linkname, p)
			}
		}
		if err != nil {
			cmd.Wait()
			return err
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func writeFile(p string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// linkPath points ~/.local/bin/taco at bin, replacing the old link in one
// rename.
func linkPath(e *env, bin string) error {
	dir := filepath.Join(e.getenv("HOME"), ".local", "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".taco-%d", os.Getpid()))
	os.Remove(tmp)
	if err := os.Symlink(bin, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "taco"))
}

// cmdVersion prints this binary's rev and its project's pin (REFERENCE.md Install).
func cmdVersion(e *env, args []string) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	if _, code, stop := parse(e, "version", fs, args, 0, 0); stop {
		return code
	}
	pin := "-"
	if root := projectRoot(e, false); root != "" {
		p, err := readPin(root)
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL taco pin: %v\n", err)
			return exitFail
		}
		if p != "" {
			pin = p
		}
	}
	fmt.Fprintf(e.stdout, "taco %s pin=%s\n", rev, pin)
	return exitOK
}

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}
