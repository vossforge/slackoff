// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Command notices prints the licence texts of every library that is built
// into the program, as one text. A release archive and the container image
// carry it next to the program, as those licences ask.
//
// The list comes from Go itself (the packages the program is built from, for
// the system named by GOOS and GOARCH), the texts from the copies Go already
// has on this machine. Nothing is downloaded.
//
// Usage: go run ./tools/notices > THIRD_PARTY_LICENSES.txt
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const program = "./cmd/slackoff"

// module is one library: its name, its version and where its files are.
type module struct{ path, version, dir string }

func main() {
	mods, err := modules()
	if err == nil {
		err = write(os.Stdout, mods)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

// modules asks Go which libraries the program is built from.
func modules() ([]module, error) {
	format := "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}"
	out, err := exec.Command("go", "list", "-deps", "-f", format, program).Output()
	if err != nil {
		return nil, errors.New("go could not list what the program is built from")
	}
	return parse(out), nil
}

// parse reads the list: one library per line, each named once, by name.
func parse(out []byte) []module {
	seen := map[string]bool{}
	var mods []module
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		mods = append(mods, module{f[0], f[1], f[2]})
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].path < mods[j].path })
	return mods
}

// licences returns the names of the licence files at the top of a folder.
func licences(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		upper := strings.ToUpper(e.Name())
		for _, start := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE"} {
			if e.Type().IsRegular() && strings.HasPrefix(upper, start) {
				names = append(names, e.Name())
				break
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

// write prints every library with its licence texts. A library without a
// licence file is an error: its text must not be silently left out.
func write(w io.Writer, mods []module) error {
	out := bufio.NewWriter(w)
	fmt.Fprintln(out, "Slackoff is built with the libraries below. Each is used under its own licence.")
	for _, m := range mods {
		names, err := licences(m.dir)
		if err != nil || len(names) == 0 {
			return fmt.Errorf("no licence file found for %s", m.path)
		}
		for _, name := range names {
			text, err := os.ReadFile(filepath.Join(m.dir, name))
			if err != nil {
				return fmt.Errorf("the licence of %s could not be read", m.path)
			}
			fmt.Fprintf(out, "\n%s\n%s %s (%s)\n%s\n\n", strings.Repeat("=", 78), m.path, m.version, name, strings.Repeat("=", 78))
			out.Write(bytes.TrimRight(text, "\n \t\r"))
			fmt.Fprintln(out)
		}
	}
	return out.Flush()
}
