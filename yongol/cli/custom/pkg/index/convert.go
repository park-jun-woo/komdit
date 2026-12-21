package index

import (
	"context"
	_ "embed"
	"fmt"
	gofast "github.com/go-fast-docs/go-fast"
	core "github.com/go-fast-docs/go-fast-core"
	tm "github.com/toulminhq/toulmin/go/pkg/toulmin"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed paddle.py
var paddleScript string

const paddle = "paddleocr-vl-1.5"

func detectorReady() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "python", "-P", "-c", paddleScript, "detector").Run() != nil {
		fmt.Fprintln(os.Stderr, "WARN: standalone image OCR disabled. Check PP-OCRv5_mobile_det.onnx, onnxruntime and opencv-python-headless. PDF OCR is unaffected.")
		return false
	}
	return true
}

func paddleReady() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, "python", "-P", "-c", `
import sys
try:
    import torch
except ImportError:
    sys.exit(10)
if not torch.cuda.is_available():
    sys.exit(11)
if not torch.cuda.is_bf16_supported(including_emulation=False):
    sys.exit(12)
try:
    from markitdown import MarkItDown
    from transformers import AutoProcessor, AutoModelForImageTextToText
    import pypdfium2, PIL
except ImportError:
    sys.exit(13)
`)
	reason := ""
	if err := check.Run(); err != nil {
		reason = "Python 3.11+ or OCR runtime unavailable"
		if e, ok := err.(*exec.ExitError); ok {
			switch e.ExitCode() {
			case 10:
				reason = "PyTorch not installed"
			case 11:
				reason = "CUDA GPU unavailable"
			case 12:
				reason = "GPU lacks native BF16 support"
			case 13:
				reason = "missing OCR Python dependencies"
			}
		}
	} else {
		dir := os.Getenv("KOMDIT_OCR_MODEL")
		weights, _ := filepath.Glob(filepath.Join(dir, "*.safetensors"))
		if len(weights) == 0 {
			reason = "check KOMDIT_OCR_MODEL: missing safetensors"
		}
		if info, err := os.Stat(filepath.Join(dir, "config.json")); err != nil || !info.Mode().IsRegular() {
			reason = "check KOMDIT_OCR_MODEL: missing config.json"
		}
	}
	if reason != "" {
		fmt.Fprintf(os.Stderr, "WARN: PaddleOCR disabled (%s). Skipping uncached images; PDFs use standard conversion.\n", reason)
		return false
	}
	return true
}

func converter(path string) string {
	ctx := tm.NewContext()
	ctx.Set("ext", strings.ToLower(filepath.Ext(path)))
	ctx.Set("image", imageFile(path))
	ctx.Set("ocr", os.Getenv("KOMDIT_OCR_MODEL") != "")
	ctx.Set("caption", os.Getenv("KOMDIT_IMAGE_MODEL") != "")
	for _, route := range []struct {
		name  string
		graph *tm.Graph
	}{
		{"unhwp", useHWPGraph}, {paddle, useOCRGraph}, {qwen, useCaptionGraph},
		{"markitdown", plainPDFGraph}, {"markitdown", officeFileGraph}, {"go-fast", legacyFileGraph},
	} {
		if v, _, err := route.graph.Evaluate(ctx); err == nil && v > 0 {
			return route.name
		}
	}
	return ""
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
	if name == paddle {
		var worker ocrWorker
		defer worker.stop()
		return worker.request([]string{path})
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
