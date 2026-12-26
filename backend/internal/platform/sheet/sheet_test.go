package sheet

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// A small file can name a cell far to the right in every line, which takes gigabytes once it is unpacked.
func TestWideFilesAreRefused(t *testing.T) {
	f := excelize.NewFile()
	if err := f.SetCellValue("Sheet1", "XFD2", "x"); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Lines(b.Bytes()); err == nil {
		t.Error("the workbook was accepted")
	}
	if _, _, err := Lines([]byte("a,b\n" + strings.Repeat(",", maxCells+1) + "x\n")); err == nil {
		t.Error("the CSV file was accepted")
	}
	lines, _, err := Lines([]byte("a,b\n1" + strings.Repeat(",", maxCells+1) + "\n"))
	if err != nil || len(lines) != 2 || len(lines[1]) != 1 {
		t.Errorf("empty cells at the end: %v %v", lines, err)
	}
}
