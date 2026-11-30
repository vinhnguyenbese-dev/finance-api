package categorizer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Option is one category the model may choose from.
type Option struct {
	Code string
	Name string
}

// DefaultOptions are the seeded categories (db/seed/seed.sql), except
// CodeInternal: a wrong guess there would hide real spending from the reports.
var DefaultOptions = []Option{
	{CodeFood, "Ăn uống"},
	{CodeMove, "Di chuyển"},
	{CodeBill, "Hoá đơn"},
	{CodeShop, "Mua sắm"},
	{CodeHealth, "Sức khoẻ"},
	{CodeEntertainment, "Giải trí"},
	{CodeSalary, "Lương"},
	{CodeTransfer, "Chuyển tiền"},
	{CodeOther, "Khác"},
	{CodeDebt, "Nợ"},
	{CodeInvest, "Đầu tư"},
}

// OllamaConfig configures OllamaCategorizer.
type OllamaConfig struct {
	BaseURL       string        // http://localhost:11434, or http://host.docker.internal:11434 in Docker
	Model         string        // e.g. qwen2.5:3b
	Timeout       time.Duration // per request; the caller never waits longer
	MinConfidence int           // below this the category is not assigned
}

// OllamaCategorizer asks a local LLM through Ollama's /api/chat. It is the
// last and most expensive step of the chain.
type OllamaCategorizer struct {
	cfg     OllamaConfig
	options []Option
	client  *http.Client
}

// NewOllamaCategorizer returns an OllamaCategorizer choosing among options.
func NewOllamaCategorizer(cfg OllamaConfig, options []Option) *OllamaCategorizer {
	return &OllamaCategorizer{cfg: cfg, options: options, client: &http.Client{}}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Format   map[string]any `json:"format"` // JSON schema: the model must answer in this shape
	Options  map[string]any `json:"options"`
}

type chatResponse struct {
	Message chatMessage `json:"message"`
}

// answer is what the model must put in message.content.
type answer struct {
	Category   string `json:"category"`
	Confidence int    `json:"confidence"`
}

// Fallback reasons, logged so it is clear why AI did not categorize.
const (
	reasonTimeout         = "timeout"
	reasonError           = "error"
	reasonBadResponse     = "bad_response"
	reasonUnknownCategory = "unknown_category"
	reasonLowConfidence   = "low_confidence"
)

// Categorize sends only the description (long digit runs such as account
// numbers masked) and the category list. Any failure returns an error so
// the chain falls back; a low confidence returns a Result without Code but
// with the confidence, so the caller can store it and let the user choose.
func (o *OllamaCategorizer) Categorize(ctx context.Context, in Input) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, o.cfg.Timeout)
	defer cancel()

	ans, err := o.ask(ctx, maskNumbers(in.Description))
	if err != nil {
		reason := reasonError
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			reason = reasonTimeout
		case errors.Is(err, errBadResponse):
			reason = reasonBadResponse
		}
		slog.WarnContext(ctx, "ai categorizer fallback", "reason", reason, "err", err)
		return Result{}, fmt.Errorf("ollama (%s): %w", reason, err)
	}

	conf := min(max(ans.Confidence, 0), 100)
	if !o.known(ans.Category) {
		slog.InfoContext(ctx, "ai categorizer fallback", "reason", reasonUnknownCategory, "category", ans.Category)
		return Result{Confidence: conf, By: ByAI}, nil
	}
	if conf < o.cfg.MinConfidence {
		slog.InfoContext(ctx, "ai categorizer fallback", "reason", reasonLowConfidence,
			"category", ans.Category, "confidence", conf, "min", o.cfg.MinConfidence)
		return Result{Confidence: conf, By: ByAI}, nil
	}
	return Result{Code: ans.Category, Confidence: conf, By: ByAI}, nil
}

var errBadResponse = errors.New("unexpected response")

func (o *OllamaCategorizer) ask(ctx context.Context, description string) (answer, error) {
	codes := make([]string, 0, len(o.options))
	var list strings.Builder
	for _, opt := range o.options {
		codes = append(codes, opt.Code)
		fmt.Fprintf(&list, "- %s: %s\n", opt.Code, opt.Name)
	}

	body, err := json.Marshal(chatRequest{
		Model:  o.cfg.Model,
		Stream: false,
		Messages: []chatMessage{
			{Role: "system", Content: "Bạn phân loại giao dịch ngân hàng Việt Nam vào đúng một danh mục.\n" +
				"Danh mục (code: tên):\n" + list.String() +
				"Trả về JSON gồm category (một code ở trên) và confidence (0-100, mức chắc chắn)."},
			{Role: "user", Content: description},
		},
		Format: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"category":   map[string]any{"type": "string", "enum": codes},
				"confidence": map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
			},
			"required": []string{"category", "confidence"},
		},
		Options: map[string]any{"temperature": 0},
	})
	if err != nil {
		return answer{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.cfg.BaseURL, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return answer{}, fmt.Errorf("%w: status %d: %s", errBadResponse, resp.StatusCode, snippet)
	}

	var cr chatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cr); err != nil {
		if ctx.Err() != nil {
			return answer{}, ctx.Err()
		}
		return answer{}, fmt.Errorf("%w: decode body: %v", errBadResponse, err)
	}
	var ans answer
	if err := json.Unmarshal([]byte(cr.Message.Content), &ans); err != nil {
		return answer{}, fmt.Errorf("%w: model did not answer JSON: %v", errBadResponse, err)
	}
	return ans, nil
}

func (o *OllamaCategorizer) known(code string) bool {
	for _, opt := range o.options {
		if opt.Code == code {
			return true
		}
	}
	return false
}

// longNumber matches 6+ digits in a row: account, card or phone numbers.
var longNumber = regexp.MustCompile(`\d{6,}`)

// maskNumbers hides long digit runs before text leaves the machine's app.
func maskNumbers(s string) string {
	return longNumber.ReplaceAllString(s, "***")
}
