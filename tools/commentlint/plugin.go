package commentlint

import (
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("nocomments", New)
}

func New(any) (register.LinterPlugin, error) {
	return &Plugin{}, nil
}

type Plugin struct{}

func (p *Plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{Analyzer}, nil
}

func (p *Plugin) GetLoadMode() string {
	return register.LoadModeSyntax
}

var Analyzer = &analysis.Analyzer{
	Name: "nocomments",
	Doc:  "rejects non-directive comments in Go sources",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, ".gen.go") {
			continue
		}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if allowedComment(comment.Text) {
					continue
				}
				pass.Reportf(comment.Pos(), "comment is not allowed: %s", comment.Text)
			}
		}
	}
	return nil, nil
}

func allowedComment(text string) bool {
	if strings.HasPrefix(text, "//go:") ||
		strings.HasPrefix(text, "// +build") ||
		strings.HasPrefix(text, "//nolint") ||
		strings.HasPrefix(text, "//line ") ||
		strings.HasPrefix(text, "//export ") {
		return true
	}
	return strings.HasPrefix(text, "// Code generated ") && strings.HasSuffix(text, " DO NOT EDIT.")
}
