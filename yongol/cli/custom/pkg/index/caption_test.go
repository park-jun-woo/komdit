package index

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCaptionWorker(t *testing.T) {
	if os.Getenv("KOMDIT_MOCK_CAPTION") == "1" {
		var paths []string
		if json.NewDecoder(os.Stdin).Decode(&paths) != nil || len(paths) != 2 {
			os.Exit(1)
		}
		fmt.Println(`{"page":"창가의 소파"}`)
		fmt.Println(`{"done":true}`)
		fmt.Println(`{"error":"UnidentifiedImageError"}`)
		return
	}
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_OCR_MODEL", "")
	t.Setenv("KOMDIT_IMAGE_MODEL", "local")
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	db, e := sql.Open("sqlite", home+"/index.db")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	var files []*record
	for i, data := range []string{"photo", "bad", "photo"} {
		p := fmt.Sprintf("photo%d.jpg", i)
		if e = os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		r, e := inspect(p)
		if e != nil {
			t.Fatal(e)
		}
		files = append(files, r)
	}
	c := captioner{root: "local", parallel: 2}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCaptionWorker$")
	cmd.Env = append(cmd.Environ(), "KOMDIT_MOCK_CAPTION=1")
	if e = c.worker.open(cmd); e != nil {
		t.Fatal(e)
	}
	got, _, e := c.prepare(tx, files, nil)
	if e != nil || len(got) != 2 || got[files[1].digest].err == nil {
		t.Fatal(e, got)
	}
	r := files[0]
	if _, e = tx.Exec("INSERT INTO cache VALUES (?,?)", ocrKey(r, 3), "원본 텍스트"); e != nil {
		t.Fatal(e)
	}
	r.id = 1
	if _, e = tx.Exec("INSERT INTO files(id) VALUES (1)"); e != nil {
		t.Fatal(e)
	}
	if n, e := (batchMode{}).processFiles(tx, nil, files[:1], nil, false, 3, 1, 0); n != 0 || e != nil {
		t.Fatal(e, n)
	}
	b, e := os.ReadFile("docs/000001.md")
	if e != nil || !strings.Contains(string(b), "원본 텍스트\n\n## 이미지 설명 (AI 생성)\n\n창가의 소파") {
		t.Fatal(e, string(b))
	}
	if !strings.Contains(addCaption(files[2], "", got[r.digest]), "창가의 소파") {
		t.Fatal("photo missing")
	}
}

func TestImageSettings(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "")
	t.Setenv("KOMDIT_IMAGE_MODEL", "")
	if supported("x.png") || converter("x.pdf") != "markitdown" {
		t.Fatal("default")
	}
	t.Setenv("KOMDIT_IMAGE_MODEL", "local")
	if converter("x.png") != qwen || converter("x.pdf") != "markitdown" {
		t.Fatal("image only")
	}
	t.Setenv("KOMDIT_OCR_MODEL", "ocr")
	if converter("x.png") != paddle {
		t.Fatal("preserve OCR")
	}
	for s, want := range map[string]int{"": 1, "8": 8, "2": 2, "9": 0, "bad": 0, "0": 0} {
		t.Setenv("KOMDIT_IMAGE_PARALLEL", s)
		if got, e := imageParallel(); got != want || (e != nil) != (want == 0) {
			t.Fatal(s, got, e)
		}
	}
}
