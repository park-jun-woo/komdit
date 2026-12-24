package index

import (
	"archive/zip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	gofast "github.com/go-fast-docs/go-fast"
	core "github.com/go-fast-docs/go-fast-core"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed paddle.py
var paddleScript string

const paddle = "paddleocr-vl-1.5"

// pythonName prefers python, which an active virtual environment provides.
// Many Linux systems have only python3 outside of one. On Windows that name
// is often just a link to the store, so it is not tried there.
func pythonName() string {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("python"); err != nil {
			if _, err = exec.LookPath("python3"); err == nil {
				return "python3"
			}
		}
	}
	return "python"
}

func detectorReady(parent context.Context) bool {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, pythonName(), "-P", "-c", paddleScript, "detector")
	cmd.Env = append(cmd.Environ(), ocrModelEnv())
	if cmd.Run() != nil {
		if parent.Err() != nil {
			return false
		}
		fmt.Fprintln(os.Stderr, "WARN: standalone image OCR disabled. Check PP-OCRv5_mobile_det.onnx, onnxruntime and opencv-python-headless. PDF OCR is unaffected.")
		return false
	}
	return true
}

func paddleReady(parent context.Context) bool {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, pythonName(), "-P", "-c", `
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
		if parent.Err() != nil {
			return false
		}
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
		dir := setting("OCR_MODEL")
		weights, _ := filepath.Glob(filepath.Join(dir, "*.safetensors"))
		if len(weights) == 0 {
			reason = "check MDMAN_OCR_MODEL: missing safetensors"
		}
		if info, err := os.Stat(filepath.Join(dir, "config.json")); err != nil || !info.Mode().IsRegular() {
			reason = "check MDMAN_OCR_MODEL: missing config.json"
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
	ctx.Set("ocr", setting("OCR_MODEL") != "")
	ctx.Set("caption", setting("IMAGE_MODEL") != "")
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

func convert(path, name string) (string, error) { return batchMode{}.convert(path, name) }
func (mode batchMode) convert(path, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("unsupported document: %s", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if name == paddle {
		worker := ocrWorker{mode: batchMode{ctx: mode.ctx}}
		defer worker.stop()
		return worker.request([]string{path})
	}
	ctx, cancel := context.WithTimeout(mode.context(), 3*time.Minute)
	defer cancel()
	if name == "go-fast" {
		return readFast(ctx, abs)
	}
	args := []string{abs}
	if name == "unhwp" {
		args = []string{"md", abs}
	}
	cmd := endWith(exec.CommandContext(ctx, name, args...))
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
	body = strings.ReplaceAll(body, "\x00", "")
	if verdict(emptyOutputGraph, "chars", int64(len(strings.TrimSpace(body)))) {
		return "", fmt.Errorf("%s: empty output after NUL removal", name)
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
	if verdict(missingOutputGraph, "missing", doc == nil) {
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

// Inspect only positive structural evidence. A parser error alone may be
// an unsupported variant or a transient read error.
func sourceIssue(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return ""
	}
	if verdict(emptySourceGraph, "size", stat.Size()) {
		return "SKIP: 빈 파일 (0 bytes)"
	}
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	head := string(buf[:n])
	expected := strings.ToLower(filepath.Ext(path))
	if verdict(blankDocumentGraph, "blank", ownerRecord(f, stat.Size(), expected)) {
		return "SKIP: Excel 임시 잠금 파일"
	}
	if verdict(blankDocumentGraph, "blank", paddingOnly(f, stat.Size(), head)) {
		return "SKIP: 공백 또는 NUL만 포함"
	}
	expected = map[string]string{".pdf": "pdf", ".docx": "docx", ".xlsx": "xlsx", ".pptx": "pptx", ".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".jfif": "jpeg", ".gif": "gif", ".hwp": "ole", ".doc": "ole", ".xls": "ole", ".ppt": "ole", ".hwpx": "hwpx"}[expected]
	format := ""
	for sig, name := range map[string]string{"%PDF-": "pdf", "\x89PNG\r\n\x1a\n": "png", "\xff\xd8\xff": "jpeg", "GIF87a": "gif", "GIF89a": "gif"} {
		if strings.HasPrefix(head, sig) {
			format = name
		}
	}
	if strings.HasPrefix(head, "PK\x03\x04") {
		z, err := zip.NewReader(f, stat.Size())
		if verdict(brokenSourceGraph, "broken", errors.Is(err, zip.ErrFormat)) {
			return "WARN: ZIP 손상 의심 (디렉터리 오류)"
		}
		if err != nil {
			return ""
		}
		var types, encrypted, broken bool
		parts := map[string]string{"word/document.xml": "docx", "xl/workbook.xml": "xlsx", "ppt/presentation.xml": "pptx", "Contents/content.hpf": "hwpx"}
		var matches []string
		for _, part := range z.File {
			if part.Name == "[Content_Types].xml" {
				types = true
			}
			if kind, ok := parts[part.Name]; ok {
				matches = append(matches, kind)
			}
			encrypted = encrypted || part.Flags&1 != 0
		}
		if verdict(encryptedSourceGraph, "encrypted", encrypted) {
			return sourceReason("encrypted", "암호화된 ZIP 항목")
		}
		if len(matches) == 1 && (types || matches[0] == "hwpx") {
			format = matches[0]
		}
		for _, part := range z.File {
			if parts[part.Name] == "" || part.UncompressedSize64 > 32<<20 {
				continue
			}
			rc, e := part.Open()
			if e != nil {
				continue
			}
			_, e = io.Copy(io.Discard, io.LimitReader(rc, 32<<20+1))
			rc.Close()
			broken = broken || errors.Is(e, zip.ErrChecksum)
		}
		if verdict(brokenSourceGraph, "broken", broken) {
			return sourceReason("checksum", "손상된 ZIP 본문 (CRC 불일치)")
		}
	}
	if format == "pdf" && expected == "pdf" {
		tail := make([]byte, min(stat.Size(), 4096))
		_, err := f.ReadAt(tail, stat.Size()-int64(len(tail)))
		if verdict(brokenSourceGraph, "broken", err == nil && !strings.Contains(string(tail), "%%EOF")) {
			return "WARN: PDF 손상 의심 (끝 표식 누락)"
		}
	}
	if verdict(wrongFormatGraph, "format", format, "expected", expected) {
		return sourceReason("mismatch", fmt.Sprintf("확장자 불일치 (%s, 실제 %s)", expected, format))
	}
	return ""
}
func sourceReason(evidence, detail string) string {
	if verdict(permanentSourceGraph, "evidence", evidence) {
		return "PERMANENT: " + detail
	}
	return detail
}
