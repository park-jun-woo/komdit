package index

import (
	"context"
	"fmt"
	gofast "github.com/go-fast-docs/go-fast"
	core "github.com/go-fast-docs/go-fast-core"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

func converter(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".hwp", ".hwpx":
		return "unhwp"
	case ".docx", ".xlsx", ".pptx", ".pdf", ".html", ".htm", ".csv":
		return "markitdown"
	case ".doc", ".ppt", ".xls", ".tsv", ".txt", ".eml", ".msg", ".mbox", ".odt", ".ods", ".odp", ".rtf":
		return "go-fast"
	default:
		return ""
	}
}

func supported(path string) bool { return converter(path) != "" }

func convert(path, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("unsupported document: %s", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if name == "go-fast" {
		return readFast(ctx, abs)
	}
	args := []string{abs}
	if name == "unhwp" {
		args = []string{"md", abs}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	// Windows pipes otherwise use the locale encoding for Python stdout.
	cmd.Env = append(cmd.Environ(), "PYTHONIOENCODING=utf-8", "UNHWP_NO_UPDATE_CHECK=1")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s: %w", name, ctx.Err())
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return cleanBody(name, string(out))
}
func cleanBody(name, out string) (string, error) {
	if !utf8.ValidString(out) {
		return "", fmt.Errorf("%s: invalid UTF-8", name)
	}
	body := strings.TrimPrefix(out, "\uFEFF")
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if strings.TrimSpace(body) == "" || strings.ContainsRune(body, 0) {
		return "", fmt.Errorf("%s: empty or binary output", name)
	}
	return body, nil
}

func readFast(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", err
	}
	var reader gofast.Extractor
	doc, err := reader.Extract(ctx, f, stat.Size(), &core.Options{Name: filepath.Base(path), Workers: 4})
	if err != nil {
		return "", fmt.Errorf("go-fast: %w", err)
	}
	if doc == nil {
		return "", fmt.Errorf("go-fast: missing document")
	}
	// The default Markdown renderer omits worksheet names.
	if len(doc.Parts) > 0 && doc.Parts[0].Kind == core.PartSheet {
		var b strings.Builder
		for i := range doc.Parts {
			part := &doc.Parts[i]
			if part.Name != "" {
				fmt.Fprintf(&b, "## %s\n\n", strings.Join(strings.FieldsFunc(part.Name, func(r rune) bool { return r == '\n' || r == '\r' }), " "))
			}
			b.WriteString(part.Markdown())
			b.WriteString("\n\n")
		}
		return cleanBody("go-fast", b.String())
	}
	return cleanBody("go-fast", doc.Markdown())
}
