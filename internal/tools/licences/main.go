// Command licences writes the licence texts of every module linked into
// scoot, for a release to carry. It is generated when a release is built and
// never committed (Go drivers spec #209, change R, "licence texts").
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type module struct {
	Path, Version, Dir string
	Main               bool
	// Held is the directory of third_party/ the module is built from.
	Held string
}

// generate returns the file for the build of pkg, in the module at root, for
// one platform.
func generate(root, pkg, goos, goarch string) ([]byte, error) {
	modules, err := linked(root, pkg, goos, goarch)
	if err != nil {
		return nil, err
	}
	held, err := heldDrivers(root)
	if err != nil {
		return nil, err
	}
	for _, d := range held {
		if i := slices.IndexFunc(modules, func(m module) bool { return m.Path == d.Path }); i >= 0 {
			modules[i].Held = d.Held
		} else {
			modules = append(modules, d)
		}
	}
	slices.SortFunc(modules, func(a, b module) int { return strings.Compare(a.Path, b.Path) })
	var out bytes.Buffer
	if err := goItself(&out, root); err != nil {
		return nil, err
	}
	var missing []string
	for _, m := range modules {
		files, licensed, err := licenceFiles(m.Dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		// Scoot's own module is not held to a licence here: its LICENSE and
		// NOTICE are carried beside this file, and what is ported into it
		// carries its own, further down.
		if !licensed && !m.Main {
			missing = append(missing, m.Path+" "+m.Version)
		}
		for _, file := range files {
			if m.Main && !strings.Contains(file, "/") {
				continue
			}
			text, err := os.ReadFile(filepath.Join(m.Dir, filepath.FromSlash(file)))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.Path, err)
			}
			title := strings.TrimSpace(m.Path+" "+m.Version) + ": " + file
			if m.Held != "" {
				title += " (scoot's changed copy, " + m.Held + ")"
			}
			section(&out, title, text)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no licence text found for %s", strings.Join(missing, ", "))
	}
	return out.Bytes(), nil
}

func section(out *bytes.Buffer, title string, text []byte) {
	rule := strings.Repeat("=", 80)
	fmt.Fprintf(out, "%s\n%s\n%s\n\n%s\n\n", rule, title, rule, bytes.TrimRight(text, "\r\n"))
}

var (
	// A licence is what a module must have at its top.
	licenceName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|unlicense)([-._].*)?$`)
	// What goes with a licence is carried too.
	noticeName = regexp.MustCompile(`(?i)^(notice|patents|copyright|attribution)([-._].*)?$`)
)

// licenceFiles lists the licence and notice files of the module at dir, by
// their slash-separated paths in it, and reports whether there is a licence at
// its top. The whole tree is read, for the code a module vendors inside
// itself.
func licenceFiles(dir string) (files []string, licensed bool, err error) {
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path == dir {
				return nil
			}
			if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return fs.SkipDir
			}
			// Another module, which is read if it is linked.
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".go") || !licenceName.MatchString(name) && !noticeName.MatchString(name) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == name && licenceName.MatchString(name) {
			licensed = true
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, licensed, err
}

// linked lists the modules with a package in the build of pkg.
func linked(root, pkg, goos, goarch string) ([]module, error) {
	// cgo is how scoot is built: without it the listing would leave out what
	// only cgo files import.
	out, err := goTool(root, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=1"},
		"list", "-deps", "-json=Module", pkg)
	if err != nil {
		return nil, err
	}
	var modules []module
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct{ Module *module }
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if p.Module != nil && !slices.ContainsFunc(modules, func(m module) bool { return m.Path == p.Module.Path }) {
			modules = append(modules, *p.Module)
		}
	}
	return modules, nil
}

// heldDrivers lists the changed drivers in third_party/, which go.mod names by
// a replace (ADR 0019). They are carried whether or not a build links them.
func heldDrivers(root string) ([]module, error) {
	out, err := goTool(root, nil, "mod", "edit", "-json")
	if err != nil {
		return nil, err
	}
	var mod struct {
		Require []struct{ Path, Version string }
		Replace []struct{ Old, New struct{ Path string } }
	}
	if err := json.Unmarshal(out, &mod); err != nil {
		return nil, err
	}
	var held []module
	for _, r := range mod.Replace {
		dir := strings.TrimPrefix(r.New.Path, "./")
		if !strings.HasPrefix(dir, "third_party/") {
			continue
		}
		m := module{Path: r.Old.Path, Held: dir, Dir: filepath.Join(root, filepath.FromSlash(dir))}
		for _, req := range mod.Require {
			if req.Path == m.Path {
				m.Version = req.Version
			}
		}
		held = append(held, m)
	}
	return held, nil
}

// goItself writes the licence of the toolchain that builds: its standard
// library and runtime are in the binary.
func goItself(out *bytes.Buffer, root string) error {
	env, err := goTool(root, nil, "env", "GOROOT", "GOVERSION")
	if err != nil {
		return err
	}
	goroot, version, _ := strings.Cut(strings.TrimSpace(string(env)), "\n")
	for _, file := range []string{"LICENSE", "PATENTS"} {
		text, err := os.ReadFile(filepath.Join(goroot, file))
		if err != nil {
			return fmt.Errorf("no licence text found for the Go standard library: %w", err)
		}
		section(out, "Go standard library and runtime "+version+": "+file, text)
	}
	return nil
}

func goTool(root string, env []string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Env, cmd.Stderr = root, append(os.Environ(), env...), &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

func main() {
	out := flag.String("o", "", "the file to write (required)")
	goos := flag.String("goos", "linux", "the platform of the binary the file goes with")
	goarch := flag.String("goarch", "amd64", "its architecture")
	flag.Parse()
	if *out == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: licences -o <file> [-goos <os>] [-goarch <arch>], from the repository's root")
		os.Exit(2)
	}
	text, err := generate(".", "./cmd/scoot", *goos, *goarch)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(*out), 0o755)
	}
	if err == nil {
		err = os.WriteFile(*out, text, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "licences:", err)
		os.Exit(1)
	}
}
