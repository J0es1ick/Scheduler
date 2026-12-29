package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const project = "github.com/SchedulerTeam/Scheduler/"

func TestLayerDependencies(t *testing.T) {
	allowed := map[string][]string{
		"domain":         {"domain"},
		"application":    {"domain", "application"},
		"infrastructure": {"infrastructure", "config", "domain", "application"},
	}
	for layer, dependencies := range allowed {
		t.Run(layer, func(t *testing.T) {
			files := 0
			err := filepath.WalkDir(filepath.Join("..", layer), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return nil
				}
				files++
				file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
				if err != nil {
					return err
				}
				for _, spec := range file.Imports {
					name, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						return err
					}
					if target, ok := strings.CutPrefix(name, project+"internal/"); ok {
						parent, _, _ := strings.Cut(target, "/")
						if !slices.Contains(dependencies, parent) {
							t.Errorf("%s imports %s outside %s dependencies", path, name, layer)
						}
					} else if layer != "infrastructure" && !coreDependency(layer, name) {
						t.Errorf("%s imports %s into %s", path, name, layer)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if files == 0 {
				t.Fatal("no production files found")
			}
		})
	}
}

func coreDependency(layer, name string) bool {
	root, _, _ := strings.Cut(name, "/")
	if strings.Contains(root, ".") {
		return layer == "application" && name == "github.com/google/uuid"
	}
	switch root {
	case "database":
		return layer == "domain" && name == "database/sql/driver"
	case "net":
		return name == "net/url"
	case "os", "syscall", "plugin":
		return false
	}
	return true
}
