package index

import (
	"archive/zip"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestFallbackStates(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_PADDLE_MODEL", "")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(run("init"))
	db, e := sql.Open("sqlite", home+"/index.db")
	check(e)
	defer db.Close()
	for path, content := range map[string]string{"blank.DOCX": "<w:p/>", "image.docx": "<w:p><w:r><w:drawing/></w:r></w:p>", "text.docx": "<w:p><w:r><w:t>내용</w:t></w:r></w:p>"} {
		file, e := os.Create(path)
		check(e)
		z := zip.NewWriter(file)
		for name, xml := range map[string]string{"[Content_Types].xml": "<Types/>", "word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + content + "</w:body></w:document>"} {
			w, e := z.Create(name)
			check(e)
			_, e = w.Write([]byte(xml))
			check(e)
		}
		check(z.Close())
		check(file.Close())
	}
	for _, path := range []string{"corrupt.docx", "ref.pdf", "mixed.pdf", "cached.pdf"} {
		check(os.WriteFile(path, []byte(path), 0600))
	}
	r, e := inspect("cached.pdf")
	check(e)
	_, e = db.Exec("INSERT INTO cache VALUES(?,?)", ".pdf:"+r.digest, "![](img-1)")
	check(e)
	for range 2 {
		tx, e := db.Begin()
		check(e)
		n, e := syncFiles(tx, func(path, engine string) (string, error) {
			if strings.HasSuffix(path, "mixed.pdf") {
				return "![](img-1)\n실제 본문", nil
			}
			if strings.HasSuffix(path, ".pdf") {
				return " \n![](img-1)\n\t![image](img-2) ", nil
			}
			return "", errors.New("empty or binary output")
		})
		check(e)
		check(tx.Commit())
		if n != 5 {
			t.Errorf("failures=%d", n)
		}
		for path, want := range map[string]string{"blank.DOCX": "empty", "image.docx": "failed", "text.docx": "failed", "corrupt.docx": "failed", "ref.pdf": "failed", "cached.pdf": "failed", "mixed.pdf": "active"} {
			var state, reason string
			check(db.QueryRow("SELECT state,reason FROM files WHERE path LIKE ?", "%"+path).Scan(&state, &reason))
			if state != want {
				t.Errorf("%s: %s (%s)", path, state, reason)
			}
			if path == "cached.pdf" && !strings.Contains(reason, "no searchable text") {
				t.Fatal(reason)
			}
		}
	}
}
