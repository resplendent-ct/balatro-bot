// Run from work/experiments with 'go run audit_offline.go'.
// This check reads only the project files. It is not part of rules-runner.
package main

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func load(target string) []byte {
	b, err := os.ReadFile(target)
	if err != nil {
		panic(err)
	}
	return b
}
func must(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}

func main() {
	prefix := "../release-offline-fixed/"
	imports := map[string]bool{}
	for _, key := range strings.Fields("encoding/json flag fmt math math/bits os runtime runtime/debug sort strings time") {
		imports[key] = true
	}
	seen := map[string]bool{}
	used := map[string]bool{}
	set := token.NewFileSet()
	for _, line := range strings.Split(strings.TrimSpace(string(load(prefix+"sources.txt"))), "\n") {
		sum, name, ok := strings.Cut(line, "  ")
		must(ok && name == filepath.Base(name) && !seen[name] && strings.HasSuffix(name, ".go"), line)
		seen[name] = true
		base := "../v411/"
		if strings.HasPrefix(name, "offline") {
			base = "../offline/"
		}
		source := load(base + name)
		must(fmt.Sprintf("%x", sha256.Sum256(source)) == sum, name)
		if name == "offline_test.go" {
			continue
		}
		switch name {
		case "live.go", "main.go", "recovery.go", "mock.go":
			panic(name)
		}
		f, err := parser.ParseFile(set, name, source, parser.ParseComments)
		if err != nil {
			panic(err)
		}
		for _, spec := range f.Imports {
			key, err := strconv.Unquote(spec.Path.Value)
			must(err == nil && spec.Name == nil && imports[key], name+" import "+key)
			used[key] = true
		}
		for _, block := range f.Comments {
			for _, c := range block.List {
				must(!strings.HasPrefix(c.Text, "//go:"), c.Text)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch t := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := t.X.(*ast.Ident); ok && x.Name == "os" {
					must(name == "offline.go" && (t.Sel.Name == "Stdout" || t.Sel.Name == "Stderr" || t.Sel.Name == "Exit"), "os."+t.Sel.Name)
				}
			case *ast.BasicLit:
				if t.Kind == token.STRING {
					literal, err := strconv.Unquote(t.Value)
					must(err == nil, name)
					for _, word := range []string{".jkr", "steamapps", "/applications/", "application support", "127.0.0.1", "localhost", "http://", "https://"} {
						must(!strings.Contains(strings.ToLower(literal), word), name+" literal "+word)
					}
				}
			}
			return true
		})
	}
	must(len(used) == len(imports) && seen["offline.go"] && seen["sim.go"] && seen["offline_test.go"], "release sources")
	deps := 0
	for _, line := range strings.Split(strings.TrimSpace(string(load(prefix+"dependencies.txt"))), "\n") {
		if line == "false balatrobot" {
			continue
		}
		pkg, ok := strings.CutPrefix(line, "true ")
		must(ok && pkg != "net" && !strings.HasPrefix(pkg, "net/") && pkg != "os/exec" && pkg != "plugin" && pkg != "runtime/cgo", line)
		deps++
	}
	fmt.Printf("PASS %d non-test source files, %d direct imports, %d standard packages. OS calls limited to Stdout, Stderr and Exit. No network, plugin or subprocess packages.\n", len(seen)-1, len(used), deps)
}
