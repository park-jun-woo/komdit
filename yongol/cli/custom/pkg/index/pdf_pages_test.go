package index

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestPDFPageRecovery(t *testing.T) {
	if os.Getenv("KOMDIT_PAGE_TEST") != "" {
		var req struct {
			Skip  []int
			Batch int
		}
		if json.NewDecoder(os.Stdin).Decode(&req) != nil {
			os.Exit(31)
		}
		slices.Sort(req.Skip)
		fmt.Println(`{"count":3}`)
		switch fmt.Sprint(req.Batch, req.Skip) {
		case "4 []":
			fmt.Println(`{"number":1,"page":"one"}`)
			os.Exit(33)
		case "4 [1]":
			fmt.Println(`{"number":2,"failed":"ReadError"}`)
			fmt.Println(`{"number":3,"page":"three"}`)
		case "4 [1 3]":
			fmt.Println(`{"number":2,"page":"two"}`)
		default:
			os.Exit(32)
		}
		fmt.Println(`{"done":true}`)
		os.Exit(0)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KOMDIT_PAGE_TEST", "worker")
	r := &record{path: "file.pdf", digest: "digest"}
	for round := 0; round < 3; round++ {
		db, err := openPDFPages()
		if err != nil {
			t.Fatal(err)
		}
		w := ocrWorker{}
		body, err := w.pdfWithStart(db, r, func() error {
			cmd := exec.Command(os.Args[0], "-test.run=^TestPDFPageRecovery$")
			in, err := cmd.StdinPipe()
			if err != nil {
				return err
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				return err
			}
			if err = cmd.Start(); err != nil {
				return err
			}
			w.cmd = cmd
			w.input = in
			w.output = json.NewDecoder(out)
			return nil
		})
		w.stop()
		if round < 2 && (body != []string{"", "onethree"}[round] || err == nil || !strings.Contains(err.Error(), []string{"1/3 saved", "2:ReadError"}[round])) {
			t.Fatal(body, err)
		}
		if round == 2 && (body != "onetwothree" || err != nil) {
			t.Fatal(body, err)
		}
		changed, e := resumePDF(db, &record{path: r.path, digest: "other"})
		if e != nil || len(changed.pages) != 0 {
			t.Fatal(e)
		}
		if e = db.Close(); e != nil {
			t.Fatal(e)
		}
	}
}
