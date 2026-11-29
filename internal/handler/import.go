package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// maxImportSize bounds an uploaded statement. A month of statement is a few KB.
const maxImportSize = 5 << 20 // 5 MB

// ImportService is what ImportHandler needs. *service.ImportService satisfies it.
type ImportService interface {
	Import(ctx context.Context, r io.Reader, format string) (service.ImportResult, error)
}

// ImportHandler serves POST /imports.
type ImportHandler struct {
	svc ImportService
}

// NewImportHandler returns an ImportHandler that calls svc.
func NewImportHandler(svc ImportService) *ImportHandler {
	return &ImportHandler{svc: svc}
}

type importResponse struct {
	Imported int              `json:"imported"`
	Skipped  int              `json:"skipped"`
	Errors   []rowErrorOutput `json:"errors"`
}

type rowErrorOutput struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

// Import handles POST /imports with a multipart field "file" (.csv or .xlsx).
//
// @Summary      Import a bank statement
// @Description  Reads a .csv or .xlsx statement (max 5 MB). Rows already imported are skipped; invalid rows are reported by line number.
// @Tags         imports
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file  true  "Statement file (.csv or .xlsx)"
// @Success      200   {object}  importResponse
// @Failure      400   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Router       /imports [post]
func (h *ImportHandler) Import(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportSize+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		badRequest(c, `upload the statement as multipart form field "file"`)
		return
	}
	if fh.Size > maxImportSize {
		badRequest(c, fmt.Sprintf("file is larger than %d MB", maxImportSize>>20))
		return
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(fh.Filename)), ".")

	f, err := fh.Open()
	if err != nil {
		writeError(c, fmt.Errorf("open upload: %w", err))
		return
	}
	defer f.Close()

	res, err := h.svc.Import(c.Request.Context(), f, format)
	if err != nil {
		writeError(c, err)
		return
	}

	out := importResponse{Imported: res.Imported, Skipped: res.Skipped, Errors: make([]rowErrorOutput, 0, len(res.Errors))}
	for _, e := range res.Errors {
		out.Errors = append(out.Errors, rowErrorOutput{Line: e.Line, Error: e.Message})
	}
	c.JSON(http.StatusOK, out)
}
