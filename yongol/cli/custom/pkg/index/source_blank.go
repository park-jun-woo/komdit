package index

import (
	"bytes"
	"encoding/binary"
	"golang.org/x/text/encoding/korean"
	"os"
	"strings"
	"unicode/utf16"
)

// The fixed-width Excel owner record repeats its padded ANSI name as UTF-16LE.
// Never include either copy in diagnostics.
func ownerRecord(f *os.File, size int64, ext string) bool {
	if size != 165 || (ext != ".xlsx" && ext != ".xls") {
		return false
	}
	var b [165]byte
	if _, err := f.ReadAt(b[:], 0); err != nil {
		return false
	}
	n, m := int(b[0]), int(binary.LittleEndian.Uint16(b[55:57]))
	if n < 1 || n > 54 || m < 1 || m > 54 || !bytes.Equal(b[1+n:55], bytes.Repeat([]byte{' '}, 54-n)) || !bytes.Equal(b[57+2*m:], bytes.Repeat([]byte{' ', 0}, 54-m)) {
		return false
	}
	name, err := korean.EUCKR.NewDecoder().String(string(b[1 : 1+n]))
	if err != nil || strings.ContainsRune(name, '�') || strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) {
		return false
	}
	wide := make([]uint16, m)
	for i := range wide {
		wide[i] = binary.LittleEndian.Uint16(b[57+2*i:])
	}
	return name == string(utf16.Decode(wide))
}

func paddingOnly(f *os.File, size int64, head string) bool {
	const padding = " \t\r\n\v\f\x00"
	if head == "" || strings.Trim(head, padding) != "" {
		return false
	}
	var buf [16384]byte
	for offset := int64(len(head)); offset < size; {
		chunk := buf[:min(int64(len(buf)), size-offset)]
		if _, err := f.ReadAt(chunk, offset); err != nil || len(bytes.Trim(chunk, padding)) != 0 {
			return false
		}
		offset += int64(len(chunk))
	}
	return true
}
