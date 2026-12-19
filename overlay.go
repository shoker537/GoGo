package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type overlay struct {
	Replace map[string]string
	sources map[string][]byte
	changed map[string]bool
	choices map[string]string // file-local temporary call names for type analysis
	lambdas map[string]map[string]lambda
}

func readOverlay(dir, path string) (*overlay, error) {
	abs := func(s string) string {
		if s == "" || filepath.IsAbs(s) {
			return filepath.Clean(s)
		}
		return filepath.Join(dir, s)
	}
	o := &overlay{
		Replace: map[string]string{}, sources: map[string][]byte{},
		changed: map[string]bool{}, choices: map[string]string{},
		lambdas: map[string]map[string]lambda{},
	}
	if path == "" {
		return o, nil
	}
	data, err := os.ReadFile(abs(path))
	if err != nil {
		return nil, err
	}
	var raw struct{ Replace map[string]string }
	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	for from, to := range raw.Replace {
		name := abs(from)
		if _, ok := o.Replace[name]; ok {
			return nil, fmt.Errorf("duplicate overlay path %s", name)
		}
		if to == "" {
			o.Replace[name] = ""
			// go/packages accepts contents only. Exclude deleted Go files during
			// discovery and keep the real deletion for the final command.
			if filepath.Ext(name) != ".go" {
				return nil, fmt.Errorf("unsupported non-Go overlay deletion: %s", name)
			}
			o.sources[name] = []byte("//go:build gogo_deleted && !gogo_deleted\n\npackage deleted\n")
			continue
		}
		o.Replace[name] = abs(to)
		b, err := os.ReadFile(abs(to))
		if err != nil {
			return nil, err
		}
		o.sources[name] = b
	}
	return o, nil
}

func (o *overlay) write(dir string) (string, error) {
	i := 0
	for name := range o.changed {
		for marker := range o.lambdas[name] {
			if bytes.Contains(o.sources[name], []byte(marker)) {
				return "", fmt.Errorf("%s: could not infer lambda signature", name)
			}
		}
		i++
		target := filepath.Join(dir, fmt.Sprint(i), filepath.Base(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, o.sources[name], 0600); err != nil {
			return "", err
		}
		o.Replace[name] = target
	}
	data, err := json.Marshal(o)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "overlay.json")
	return path, os.WriteFile(path, data, 0600)
}
