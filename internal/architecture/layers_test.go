package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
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

func TestAdaptersDelegateStorage(t *testing.T) {
	sqlStatement := regexp.MustCompile("(?is)^\\s*(?:SELECT\\s+|INSERT\\s+INTO\\b|UPDATE\\s+\\w+\\s+SET\\b|DELETE\\s+FROM\\b|WITH\\s+\\w+\\s+AS\\s*\\()")
	root := filepath.Join("..", "adapters")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		adapter, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
		if adapter == "assistant" || adapter == "maxbot" || adapter == "site" {
			for _, spec := range file.Imports {
				name, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if name == "database/sql" || name == "github.com/jmoiron/sqlx" ||
					strings.HasPrefix(name, "github.com/jackc/pgx") ||
					strings.HasPrefix(name, project+"internal/infrastructure/") {
					t.Errorf("%s must use application ports instead of %s", path, name)
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if ok && lit.Kind == token.STRING {
				value, err := strconv.Unquote(lit.Value)
				if err == nil && sqlStatement.MatchString(value) {
					t.Errorf("%s contains SQL in an adapter", files.Position(lit.Pos()))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
