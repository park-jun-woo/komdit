package index

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
)

// Do not turn an OCR failure into a successful search document just because
// the next converter emitted image placeholders. Keep mixed text intact.
var onlyImages = regexp.MustCompile(`^([[:space:]]*!\[[^\]\n]*\]\([^()\n]*\))+$`)
var errOnlyImages = errors.New("image references only: no searchable text")

func imageReferencesOnly(engine, body string) bool {
	if engine != "markitdown" && engine != "go-fast" {
		return false
	}
	return onlyImages.MatchString(strings.TrimSpace(body))
}

// Check the source independently of a converter's error message. Corrupt,
// encrypted or drawing-only documents must remain visible as failures.
func blankDOCX(path string) bool {
	z, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer z.Close()
	var doc *zip.File
	hasTypes := false
	for _, f := range z.File {
		switch {
		case f.Name == "[Content_Types].xml":
			hasTypes = true
		case f.Name == "word/document.xml":
			if doc != nil {
				return false
			}
			doc = f
		case strings.HasPrefix(f.Name, "word/header"), strings.HasPrefix(f.Name, "word/footer"), strings.HasPrefix(f.Name, "word/media/"):
			return false
		}
	}
	if !hasTypes || doc == nil || doc.UncompressedSize64 > 8<<20 {
		return false
	}
	r, err := doc.Open()
	if err != nil {
		return false
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	depth := 0
	root, body := false, false
	for {
		t, err := d.Token()
		if err == io.EOF {
			return root && body && depth == 0
		}
		if err != nil {
			return false
		}
		switch v := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || v.Name.Local != "document" {
					return false
				}
				root = true
			}
			if depth == 1 && v.Name.Local == "body" {
				body = true
			}
			switch v.Name.Local {
			case "drawing", "pict", "object", "altChunk", "sym", "fldSimple", "equation", "imagedata":
				return false
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if strings.TrimSpace(string(v)) != "" {
				return false
			}
		}
	}
}
