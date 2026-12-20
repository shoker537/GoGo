package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"

	"gogo/extensions"

	"golang.org/x/tools/go/packages"
)

// Normalize GoGo syntax in build-selected files before deciding whether
// the dependency graph needs full type checking.
func candidates(cfg packages.Config, patterns []string, root string, ov *overlay) (map[string]bool, error) {
	cfg.Mode = packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedDeps | packages.NeedModule
	pkgs, err := packages.Load(&cfg, patterns...)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	seen := map[string]bool{}
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if err != nil || p.Module != nil && !p.Module.Main {
			return
		}
		for _, path := range p.GoFiles {
			if seen[path] || !filepath.IsAbs(path) {
				continue
			}
			seen[path] = true
			if rel, e := filepath.Rel(root, path); e == nil && filepath.IsLocal(rel) {
				continue
			}
			src, ok := ov.sources[path]
			if !ok {
				src, err = os.ReadFile(path)
				if err != nil {
					return
				}
			}
			f, normalized, e := parseSource(path, src, ov)
			if e != nil {
				err = e
				return
			}
			if f == nil {
				continue
			}
			if normalized != nil {
				ov.sources[path], ov.changed[path] = normalized, true
			}
			if ov.choices[path] != "" || len(ov.lambdas[path]) != 0 {
				files[path] = true
				continue
			}
			ast.PreorderStack(f, nil, func(n ast.Node, parents []ast.Node) bool {
				switch node := n.(type) {
				case *ast.ReturnStmt:
					if partialResults(node, parents) != nil {
						files[path] = true
					}
				case *ast.CallExpr:
					sel, ok := node.Fun.(*ast.SelectorExpr)
					if isTry(node) || resultHelper(node) != "" || ok && extensions.Registered(sel.Sel.Name) {
						files[path] = true
					}
				}
				return !files[path]
			})
		}
	})
	return files, err
}

const sourceMode = parser.SkipObjectResolution | parser.ParseComments

// Keep valid Go untouched. Insert braces first so arrow validation uses
// the same offsets as the final source. Leave unrelated errors to Go.
func parseSource(path string, src []byte, ov *overlay) (*ast.File, []byte, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, src, sourceMode)
	if f == nil || ast.IsGenerated(f) {
		return nil, nil, nil
	}
	if err == nil {
		return f, nil, nil
	}
	changed := false
	if bytes.Contains(src, []byte("if")) {
		if braced := lowerSingleIfs(path, src); braced != nil {
			src, changed = braced, true
		}
	}
	if bytes.IndexByte(src, '?') >= 0 {
		normalized, marker, e := normalizeChoices(path, src)
		if e != nil {
			return nil, nil, e
		}
		if marker != "" {
			ov.choices[path] = marker
			src, changed = normalized, true
		}
	}
	if bytes.Contains(src, []byte("->")) {
		normalized, lambdas, err := normalizeLambdas(path, src)
		if err != nil {
			return nil, nil, err
		}
		if len(lambdas) != 0 {
			ov.lambdas[path] = lambdas
			src, changed = normalized, true
		}
		out, parsed, e := lowerSwitches(path, src)
		if out != nil || e != nil {
			return parsed, out, e
		}
	}
	if !changed {
		return nil, nil, nil
	}
	f, err = parser.ParseFile(token.NewFileSet(), path, src, sourceMode)
	return f, src, err
}
