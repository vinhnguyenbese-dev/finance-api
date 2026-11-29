package importer

import (
	"errors"
	"fmt"
	"io"

	"github.com/xuri/excelize/v2"
)

// ReadXLSX parses the first sheet of an Excel statement. Rows go through the
// same ParseRecords as CSV, so both formats follow exactly the same rules.
func ReadXLSX(r io.Reader) ([]Row, []RowError, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, nil, fmt.Errorf("open xlsx: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, errors.New("xlsx has no sheet")
	}
	// GetRows returns cells as displayed in Excel (formatted text), one
	// []string per row; the index + 1 is the row number Excel shows.
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, fmt.Errorf("read sheet %q: %w", sheets[0], err)
	}

	records := make([]Record, 0, len(cells))
	for i, fields := range cells {
		records = append(records, Record{Line: i + 1, Fields: fields})
	}
	return ParseRecords(records)
}
