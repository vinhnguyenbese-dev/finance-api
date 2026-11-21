package importer

import (
	"errors"
	"io"
)

// ReadXLSX parses an Excel statement. Implemented in T11.
func ReadXLSX(io.Reader) ([]Row, []RowError, error) {
	return nil, nil, errors.New("xlsx import is not supported yet")
}
