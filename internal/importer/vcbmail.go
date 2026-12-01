package importer

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ErrNotReceipt means the mail is not a Vietcombank transfer receipt (an
// OTP, an advert, a payment order confirmation). Callers skip it silently.
var ErrNotReceipt = errors.New("not a Vietcombank transfer receipt")

// Receipt labels, matched whole: "Số tiền" must not pick up "Số tiền phí"
// or "Số tiền ghi có".
const (
	labelDate        = "Ngày, giờ giao dịch"
	labelOrder       = "Số lệnh giao dịch"
	labelBeneficiary = "Tên người hưởng"
	labelAmount      = "Số tiền"          // transfer to an account
	labelDebit       = "Số tiền trích nợ" // QR or card transfer
	labelDetails     = "Nội dung chuyển tiền"
)

var (
	receiptDay = regexp.MustCompile(`\d{2}/\d{2}/\d{4}`)
	// receiptOrder also keeps the value inside bank_ref VARCHAR(32), so a
	// strange order number fails here instead of at every insert.
	receiptOrder = regexp.MustCompile(`^\d{1,32}$`)
)

// ParseVCBReceipt reads a Vietcombank transfer receipt email ("Biên lai
// chuyển tiền qua tài khoản", or "... TÀI KHOẢN/ THẺ" for QR and card
// transfers) into an expense row. Each field is a table row: a cell with the
// Vietnamese label in bold and an English one in italics, then the value cell.
// The time of day is dropped, so 23:58 stays on its own day.
func ParseVCBReceipt(body string) (Row, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return Row{}, fmt.Errorf("read receipt html: %w", err)
	}
	if !strings.Contains(strings.ToLower(textOf(doc)), "biên lai chuyển tiền") {
		return Row{}, ErrNotReceipt
	}
	cells := receiptCells(doc)
	field := func(label string) (string, error) {
		if v := cells[label]; v != "" {
			return v, nil
		}
		return "", fmt.Errorf("receipt has no %q", label)
	}

	var row Row
	v, err := field(labelDate)
	if err != nil {
		return Row{}, err
	}
	if row.OccurredAt, err = ParseDate(receiptDay.FindString(v)); err != nil {
		return Row{}, fmt.Errorf("%q: %w", labelDate, err)
	}

	if row.BankRef, err = field(labelOrder); err != nil {
		return Row{}, err
	}
	if !receiptOrder.MatchString(row.BankRef) {
		return Row{}, fmt.Errorf("%q %q is not a number", labelOrder, row.BankRef)
	}

	amountLabel := labelDebit
	if cells[labelDebit] == "" {
		amountLabel = labelAmount
	}
	if v, err = field(amountLabel); err != nil {
		return Row{}, err
	}
	amount, err := ParseAmount(v)
	if err != nil {
		return Row{}, fmt.Errorf("%q: %w", amountLabel, err)
	}
	if amount <= 0 {
		return Row{}, fmt.Errorf("%q %q is not a positive amount", amountLabel, v)
	}
	row.Amount = -amount

	if row.Counterparty, err = field(labelBeneficiary); err != nil {
		return Row{}, err
	}
	if row.Description, err = field(labelDetails); err != nil {
		return Row{}, err
	}
	return row, nil
}

// receiptCells maps each bold label to the text of the cell after it in the
// same row. The first cell with a label wins.
func receiptCells(doc *html.Node) map[string]string {
	cells := map[string]string{}
	for n := range doc.Descendants() {
		if n.DataAtom != atom.Td {
			continue
		}
		b := findFirst(n, atom.B)
		value := nextCell(n)
		if b == nil || value == nil {
			continue
		}
		if label := textOf(b); cells[label] == "" {
			cells[label] = textOf(value)
		}
	}
	return cells
}

// findFirst returns the first element of kind a below n, at any depth.
func findFirst(n *html.Node, a atom.Atom) *html.Node {
	for d := range n.Descendants() {
		if d.DataAtom == a {
			return d
		}
	}
	return nil
}

// nextCell returns the td right after n in the same row, or nil.
func nextCell(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			if s.DataAtom == atom.Td {
				return s
			}
			return nil
		}
	}
	return nil
}

// textOf joins the text below n with single spaces, as a browser shows it.
func textOf(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
