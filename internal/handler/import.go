package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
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
// @Security  BearerAuth
// @Router       /imports [post]
func (h *ImportHandler) Import(c *gin.Context) {
	f, format, err := openUpload(c)
	var bad uploadError
	if errors.As(err, &bad) {
		badRequest(c, bad.msg)
		return
	}
	if err != nil {
		writeError(c, err)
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

// uploadError is a mistake in the upload itself (no file, too large): the
// client can fix it, so it is answered with 400. msg is the JSON API's
// English message; the web page writes its own from tooLarge.
type uploadError struct {
	msg      string
	tooLarge bool
}

func (e uploadError) Error() string { return e.msg }

// openUpload opens the statement sent as multipart field "file" (at most
// maxImportSize) and returns it with its format, the lower-case extension
// without the dot. The JSON API and the web page share it. The caller closes f.
func openUpload(c *gin.Context) (f multipart.File, format string, err error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportSize+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, "", uploadError{msg: `upload the statement as multipart form field "file"`}
	}
	if fh.Size > maxImportSize {
		return nil, "", uploadError{msg: fmt.Sprintf("file is larger than %d MB", maxImportSize>>20), tooLarge: true}
	}
	format = strings.TrimPrefix(strings.ToLower(filepath.Ext(fh.Filename)), ".")

	f, err = fh.Open()
	if err != nil {
		return nil, "", fmt.Errorf("open upload: %w", err)
	}
	return f, format, nil
}
