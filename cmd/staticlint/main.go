// Package main реализует кастомный статический анализатор GophKeeper (multichecker)
// с проверкой стандартных правил, staticcheck и наличия godoc-документации у экспортируемых символов.
package main

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/multichecker"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/atomic"
	"golang.org/x/tools/go/analysis/passes/bools"
	"golang.org/x/tools/go/analysis/passes/copylock"
	"golang.org/x/tools/go/analysis/passes/errorsas"
	"golang.org/x/tools/go/analysis/passes/httpresponse"
	"golang.org/x/tools/go/analysis/passes/loopclosure"
	"golang.org/x/tools/go/analysis/passes/lostcancel"
	"golang.org/x/tools/go/analysis/passes/nilfunc"
	"golang.org/x/tools/go/analysis/passes/printf"
	"golang.org/x/tools/go/analysis/passes/shadow"
	"golang.org/x/tools/go/analysis/passes/structtag"
	"golang.org/x/tools/go/analysis/passes/unmarshal"
	"golang.org/x/tools/go/analysis/passes/unreachable"
	"golang.org/x/tools/go/analysis/passes/unusedresult"
	"honnef.co/go/tools/staticcheck"
	"honnef.co/go/tools/stylecheck"
)

var godocAnalyzer = &analysis.Analyzer{
	Name: "godoccheck",
	Doc:  "checks that all exported types, functions, methods, constants and variables have doc comments",
	Run:  runGodocCheck,
}

func runGodocCheck(pass *analysis.Pass) (any, error) {
	if strings.Contains(pass.Pkg.Path(), "/api/gen/") {
		return nil, nil
	}

	for _, file := range pass.Files {
		filePath := pass.Fset.Position(file.Pos()).Filename
		if strings.HasSuffix(filePath, "_test.go") || strings.HasSuffix(filePath, ".pb.go") || strings.HasSuffix(filePath, ".pb.gw.go") {
			continue
		}

		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					pass.Reportf(d.Name.Pos(), "exported function or method %s must have a doc comment", d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
							pass.Reportf(s.Name.Pos(), "exported type %s must have a doc comment", s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() && d.Doc == nil && s.Doc == nil {
								pass.Reportf(name.Pos(), "exported value %s must have a doc comment", name.Name)
							}
						}
					}
				}
			}
		}
	}

	return nil, nil
}

func main() {
	analyzers := []*analysis.Analyzer{
		assign.Analyzer,
		atomic.Analyzer,
		bools.Analyzer,
		copylock.Analyzer,
		errorsas.Analyzer,
		httpresponse.Analyzer,
		loopclosure.Analyzer,
		lostcancel.Analyzer,
		nilfunc.Analyzer,
		printf.Analyzer,
		shadow.Analyzer,
		structtag.Analyzer,
		unmarshal.Analyzer,
		unreachable.Analyzer,
		unusedresult.Analyzer,
		godocAnalyzer,
	}

	for _, v := range staticcheck.Analyzers {
		if strings.HasPrefix(v.Analyzer.Name, "SA") {
			analyzers = append(analyzers, v.Analyzer)
		}
	}

	styleTargets := map[string]bool{
		"ST1000": true,
		"ST1020": true,
		"ST1021": true,
		"ST1022": true,
	}
	for _, v := range stylecheck.Analyzers {
		if styleTargets[v.Analyzer.Name] {
			analyzers = append(analyzers, v.Analyzer)
		}
	}

	multichecker.Main(analyzers...)
}
