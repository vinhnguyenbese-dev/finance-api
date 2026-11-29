package importer

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
)

// utf8BOM is what Excel writes at the start of a "CSV UTF-8" file. Left in
// place it would stick to the first header name.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// ReadCSV parses a CSV statement. The delimiter is ',' or ';' (Excel with a
// Vietnamese locale writes ';'), detected from the first line.
func ReadCSV(r io.Reader) ([]Row, []RowError, error) {
	br := bufio.NewReader(r)
	if head, _ := br.Peek(len(utf8BOM)); bytes.Equal(head, utf8BOM) {
		_, _ = br.Discard(len(utf8BOM))
	}

	cr := csv.NewReader(br)
	cr.Comma = sniffDelimiter(br)
	cr.FieldsPerRecord = -1 // statements have ragged lines above the table

	var records []Record
	var rowErrs []RowError
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			// A broken quote spoils this line only; keep reading.
			rowErrs = append(rowErrs, RowError{Line: pe.Line, Err: pe.Err})
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("read csv: %w", err)
		}
		line, _ := cr.FieldPos(0)
		records = append(records, Record{Line: line, Fields: fields})
	}

	rows, parseErrs, err := ParseRecords(records)
	if err != nil {
		return nil, nil, err
	}
	return rows, append(rowErrs, parseErrs...), nil
}

// sniffDelimiter picks ';' when the first line has more ';' than ','.
func sniffDelimiter(br *bufio.Reader) rune {
	line, _ := br.Peek(4096)
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
		return ';'
	}
	return ','
}
