package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// API server NSE / sync config bilkul load nahi karta: na eipo/ipsync/nseguard, na LoadEIPO/LoadSync.
func TestAPIServerNeverLoadsNSEConfig(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			for _, pkg := range []string{"/internal/eipo", "/internal/ipsync", "/internal/nseguard"} {
				if strings.Contains(imp.Path.Value, pkg) {
					t.Fatalf("%s %s import karta hai", name, pkg)
				}
			}
		}
		for _, fn := range []string{"LoadEIPO", "EIPOFromLookup", "LoadSync", "SyncFromLookup"} {
			if strings.Contains(string(src), fn) {
				t.Fatalf("%s %s bulata hai", name, fn)
			}
		}
	}
}
