package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

type invocation struct {
	dir, command, overlay string
	flags, patterns       []string
	insert, overlayEnd    int
	tests                 bool
}

func in(words, s string) bool { return slices.Contains(strings.Fields(words), s) }

const buildValues = "asmflags buildmode buildvcs compiler covermode coverpkg gccgoflags gcflags installsuffix ldflags mod modfile p pgo pkgdir tags toolexec"
const otherValues = "o overlay exec vet bench benchtime blockprofile blockprofilerate count coverprofile cpu cpuprofile fuzz fuzzminimizetime fuzztime list memprofile memprofilerate mutexprofile mutexprofilefraction outputdir parallel run shuffle skip timeout trace fmt f findunused"

// Track operands separately so flags passed to a program or test binary
// are never rewritten as options of the go command.
func parseInvocation(args []string) (inv invocation, ok bool) {
	i := 0
	changeDir := func() {
		if i >= len(args) {
			return
		}
		key, v, eq := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if key != "C" || !strings.HasPrefix(args[i], "-") {
			return
		}
		i++
		if !eq && i < len(args) {
			v = args[i]
			i++
		}
		inv.dir = v
	}
	changeDir()
	if i >= len(args) {
		return
	}
	inv.command = args[i]
	i++
	if !in("build run install test vet list", inv.command) {
		return
	}
	changeDir()
	inv.insert = i
	inv.tests = inv.command == "test" || inv.command == "vet"
	for i < len(args) {
		arg := args[i]
		if arg == "--" {
			i++
			if inv.command != "run" || i >= len(args) {
				inv.patterns = append(inv.patterns, args[i:]...)
				break
			}
			arg = args[i]
		}
		if !strings.HasPrefix(arg, "-") {
			if inv.command == "run" {
				if !strings.HasSuffix(arg, ".go") {
					inv.patterns = []string{arg}
					break
				}
				for ; i < len(args) && strings.HasSuffix(args[i], ".go"); i++ {
					inv.patterns = append(inv.patterns, args[i])
				}
				break
			}
			inv.patterns = append(inv.patterns, arg)
			i++
			continue
		}
		flagStart := i
		key, v, eq := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		i++
		key = strings.TrimPrefix(key, "test.")
		if key == "args" {
			break
		}
		if key == "h" || key == "help" || key == "n" || inv.command == "list" && key == "m" {
			return inv, false
		}
		if key == "test" && inv.command == "list" {
			inv.tests = v != "false"
		}
		if !eq && (in(buildValues, key) && key != "buildvcs" || in(otherValues, key)) {
			if i >= len(args) {
				return inv, false
			}
			v = args[i]
			i++
		}
		if key == "overlay" {
			inv.overlay = v
			inv.insert, inv.overlayEnd = flagStart, i
		}
		if in(buildValues, key) || in("race msan asan cover trimpath linkshared", key) {
			if eq || in(buildValues, key) && key != "buildvcs" {
				arg = "-" + key + "=" + v
			}
			inv.flags = append(inv.flags, arg)
		}
	}
	for _, p := range inv.patterns {
		if strings.Contains(p, "@") {
			return inv, false
		}
	}
	if len(inv.patterns) == 0 {
		inv.patterns = []string{"."}
	}
	return inv, true
}

func defaultOverlay(flags string) string {
	var result string
	for flags = strings.TrimSpace(flags); len(flags) > 0; flags = strings.TrimSpace(flags) {
		var field string
		if q := flags[0]; q == '"' || q == '\'' {
			field, flags, _ = strings.Cut(flags[1:], string(q))
		} else if i := strings.IndexAny(flags, " \t\r\n"); i >= 0 {
			field, flags = flags[:i], flags[i:]
		} else {
			field, flags = flags, ""
		}
		if k, v, _ := strings.Cut(strings.TrimLeft(field, "-"), "="); k == "overlay" {
			result = v
		}
	}
	return result
}

func (inv invocation) prepare(ctx context.Context, args []string, original, exe, tmp string) ([]string, error) {
	dir, err := filepath.Abs(inv.dir)
	if err != nil {
		return nil, err
	}
	probe := exec.CommandContext(ctx, original, "env", "-json", "GOFLAGS", "GOROOT", "GOVERSION")
	probe.Dir = dir
	out, err := probe.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot determine active Go toolchain: %v: %s (check GOTOOLCHAIN and GOROOT)", err, probeError(err))
	}
	var env struct{ GOFLAGS, GOROOT, GOVERSION string }
	if err = json.Unmarshal(out, &env); err != nil {
		return nil, err
	}
	if built := version.Lang(runtime.Version()); built != "" && version.Compare(version.Lang(env.GOVERSION), built) > 0 {
		return nil, fmt.Errorf("selected %s exceeds the proxy parser's %s language support, install GoGo with that SDK or use GOTOOLCHAIN=local if the module allows it", env.GOVERSION, built)
	}
	if inv.overlayEnd == 0 {
		inv.overlay = defaultOverlay(env.GOFLAGS)
	}
	ov, err := readOverlay(dir, inv.overlay)
	if err != nil {
		return nil, err
	}
	cfg := packages.Config{
		Context: ctx, Dir: dir, Tests: inv.tests, BuildFlags: inv.flags,
		Env:     append(os.Environ(), "GOGO_DISCOVERY="+exe, "GOPACKAGESDRIVER=off"),
		Mode:    packages.LoadAllSyntax | packages.NeedModule,
		Overlay: ov.sources,
	}
	err = transform(&cfg, inv.patterns, env.GOROOT, ov)
	if err != nil {
		return nil, fmt.Errorf("%s analysis: %w", env.GOVERSION, err)
	}
	if len(ov.changed) == 0 {
		return args, nil
	}
	file, err := ov.write(tmp)
	if err != nil {
		return nil, err
	}
	return slices.Replace(args, inv.insert, max(inv.insert, inv.overlayEnd), "-overlay="+file), nil
}

func probeError(err error) string {
	if exit, ok := err.(*exec.ExitError); ok {
		return strings.TrimSpace(string(exit.Stderr))
	}
	return ""
}
