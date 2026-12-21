package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentFormats(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "")
	for path, want := range map[string]string{
		"공유 문서/보고서.HwP": "unhwp", "1.hwpx": "unhwp", "계약서.DocX": "markitdown",
		"장부.XLSX": "markitdown", "1.pptx": "markitdown", "1.pdf": "markitdown",
		"1.md": "", "unknown": "", "file.docx.exe": "",
	} {
		if converter(path) != want || supported(path) != (want != "") {
			t.Errorf("unexpected converter for %q", path)
		}
	}
}

func TestFastRouting(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "")
	for _, ext := range strings.Fields("doc ppt xls tsv txt eml msg mbox odt ods odp rtf") {
		if converter("한글."+ext) != "go-fast" {
			t.Error(ext)
		}
	}
	for _, ext := range strings.Fields("docx pptx xlsx pdf html htm csv") {
		if converter("한글."+ext) != "markitdown" {
			t.Error(ext)
		}
	}
}

func TestFastFallback(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{"표.csv": "항목,수량\n배추,20\n", "장부.tsv": "항목\t수량\n배추\t20\n", "자료.txt": "배추", "메모.html": "<html><body><p>배추</p></body></html>", "메일.eml": "Subject: order\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n배추"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := run("sync"); err != nil {
			t.Fatal(err)
		}
		files, _ := filepath.Glob("docs/*.md")
		if len(files) != 5 {
			t.Fatal(files)
		}
		for _, file := range files {
			b, err := os.ReadFile(file)
			if err != nil || !strings.Contains(string(b), "converter: go-fast") || !strings.Contains(string(b), "배추") {
				t.Fatalf("%s %v %s", file, err, b)
			}
		}
	}
}

func TestOCRUnavailable(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("KOMDIT_OCR_MODEL", "")
	if supported("a.png") {
		t.Fatal("OCR should be opt-in")
	}
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"a.PNG", "b.TIFF"} {
		if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, enabled := range []bool{false, true} {
		if enabled {
			t.Setenv("KOMDIT_OCR_MODEL", t.TempDir())
			if converter("file.PDF") != paddle || converter("file.png") != paddle || converter("file.docx") != "markitdown" {
				t.Fatal("unexpected routing")
			}
		}
		out, err := os.CreateTemp(t.TempDir(), "stderr")
		if err != nil {
			t.Fatal(err)
		}
		prev := os.Stderr
		os.Stderr = out
		err = run("sync")
		os.Stderr = prev
		out.Close()
		if (err != nil) != enabled {
			t.Fatalf("enabled=%t, sync error=%v", enabled, err)
		}
		data, err := os.ReadFile(out.Name())
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if enabled {
			want = 1
		}
		if strings.Count(string(data), "WARN: PaddleOCR disabled") != want {
			t.Fatalf("unexpected warnings: %s", data)
		}
	}
}

func TestImageConverterPolicy(t *testing.T) {
	for _, tc := range []struct{ ocr, caption, image, pdf string }{
		{"", "", "", "markitdown"}, {"", "enabled", qwen, "markitdown"}, {"enabled", "", paddle, paddle}, {"enabled", "enabled", paddle, paddle},
	} {
		t.Setenv("KOMDIT_OCR_MODEL", tc.ocr)
		t.Setenv("KOMDIT_IMAGE_MODEL", tc.caption)
		for path, want := range map[string]string{"doc.PDF": tc.pdf, "photo.JPEG": tc.image, "raw.bin": "", "draft.HWP": "unhwp", "a.doC": "go-fast", "x.csv": "markitdown"} {
			if got := converter(path); got != want {
				t.Errorf("%+v: %s got %q, want %q", tc, path, got, want)
			}
		}
	}
}
