package importer

import (
	"bytes"
	"encoding/csv"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// csvToXLSX writes the cells of a CSV file into the first sheet of a new
// workbook, as text, so both files hold exactly the same data.
func csvToXLSX(t *testing.T, data []byte) *bytes.Buffer {
	t.Helper()
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, utf8BOM)))
	cr.FieldsPerRecord = -1
	records, err := cr.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	for i, rec := range records {
		for j, v := range rec {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			if err := f.SetCellStr(sheet, cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestReadXLSXMatchesCSV(t *testing.T) {
	data, err := os.ReadFile("../../db/seed/sample-statement.csv")
	if err != nil {
		t.Fatal(err)
	}

	csvRows, csvErrs, err := ReadCSV(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	xlsxRows, xlsxErrs, err := ReadXLSX(csvToXLSX(t, data))
	if err != nil {
		t.Fatal(err)
	}

	if len(csvRows) == 0 || !reflect.DeepEqual(csvRows, xlsxRows) {
		t.Fatalf("rows differ:\ncsv  %+v\nxlsx %+v", csvRows, xlsxRows)
	}
	if !reflect.DeepEqual(csvErrs, xlsxErrs) {
		t.Fatalf("row errors differ:\ncsv  %v\nxlsx %v", csvErrs, xlsxErrs)
	}
}

func TestReadXLSXSampleFile(t *testing.T) {
	f, err := os.Open("../../db/seed/sample-statement.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	rows, rowErrs, err := ReadXLSX(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 || len(rowErrs) != 2 {
		t.Fatalf("rows = %d, errors = %v; want 8 rows and 2 errors", len(rows), rowErrs)
	}
}

func TestReadXLSXNotAWorkbook(t *testing.T) {
	if _, _, err := ReadXLSX(strings.NewReader("not a zip file")); err == nil {
		t.Fatal("want an error for a file that is not xlsx")
	}
}
