// Package importer turns bank statement files (CSV, XLSX) into rows.
//
// It only parses: it never touches the database. One bad row never spoils
// the file: it is reported as a RowError and the good rows are still
// returned. Money is parsed straight into int64 VND, never through floating point.
package importer

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/categorizer"
)

// ErrNoHeader means no row looked like a table header (date, description and
// an amount or debit/credit column).
var ErrNoHeader = errors.New("no header row with date, description and amount (or debit/credit) columns")

// headerSearchRows is how far down the header row is looked for: bank
// statements often start with a few lines about the account.
const headerSearchRows = 30

// Row is one parsed statement line.
type Row struct {
	Line         int // line in the file, 1-based, for error messages
	OccurredAt   time.Time
	Amount       int64 // VND; negative = expense
	Description  string
	Counterparty string
	Ref          string // document number, used to detect re-imports
	BankRef      string // the bank's order number, "" when the text has none
}

// RowError tells which line could not be imported and why.
type RowError struct {
	Line int
	Err  error
}

func (e RowError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }

// Record is one raw line of a file: its fields and its line number.
type Record struct {
	Line   int
	Fields []string
}

type column int

const (
	colDebit column = iota
	colCredit
	colDate
	colRef
	colCounterparty
	colDescription
	colAmount
	numColumns
)

// headerAliases lists, per column, normalized words a header cell may
// contain. Columns are tried in this order, so "Số tiền ghi nợ" is a debit
// column, not an amount column.
var headerAliases = [numColumns][]string{
	colDebit:        {"GHI NO", "DEBIT"},
	colCredit:       {"GHI CO", "CREDIT"},
	colDate:         {"NGAY", "DATE"},
	colRef:          {"SO CT", "DOC NO", "SO CHUNG TU", "SO THAM CHIEU", "MA GD", "REFERENCE", "REF"},
	colCounterparty: {"DOI TAC", "COUNTERPARTY"},
	colDescription:  {"MO TA", "NOI DUNG", "DIEN GIAI", "DESCRIPTION", "DETAIL"},
	colAmount:       {"SO TIEN", "AMOUNT"},
}

// ParseRecords finds the header row, then parses every record after it.
// A blank record after the data ends the table (statements put totals and
// signatures below it). The returned error is only for a file that cannot
// be read at all; bad lines are in the []RowError.
func ParseRecords(records []Record) ([]Row, []RowError, error) {
	headerAt, cols := -1, [numColumns]int{}
	for i := 0; i < len(records) && i < headerSearchRows; i++ {
		if c, ok := matchHeader(records[i].Fields); ok {
			headerAt, cols = i, c
			break
		}
	}
	if headerAt < 0 {
		return nil, nil, ErrNoHeader
	}

	rows := []Row{}
	var rowErrs []RowError
	for _, rec := range records[headerAt+1:] {
		if isBlank(rec.Fields) {
			if len(rows) > 0 || len(rowErrs) > 0 {
				break // end of the table
			}
			continue
		}
		row, err := parseRow(rec, cols)
		if err != nil {
			rowErrs = append(rowErrs, RowError{Line: rec.Line, Err: err})
			continue
		}
		rows = append(rows, row)
	}
	return rows, rowErrs, nil
}

// matchHeader returns the index of each column (-1 = absent) when fields
// look like a header row.
func matchHeader(fields []string) ([numColumns]int, bool) {
	var cols [numColumns]int
	for i := range cols {
		cols[i] = -1
	}
	for i, f := range fields {
		text := categorizer.Normalize(f)
		for c := range numColumns {
			if cols[c] >= 0 {
				continue
			}
			if containsAny(text, headerAliases[c]) {
				cols[c] = i
				break
			}
		}
	}
	hasMoney := cols[colAmount] >= 0 || cols[colDebit] >= 0 || cols[colCredit] >= 0
	return cols, cols[colDate] >= 0 && cols[colDescription] >= 0 && hasMoney
}

func parseRow(rec Record, cols [numColumns]int) (Row, error) {
	get := func(c column) string {
		i := cols[c]
		if i < 0 || i >= len(rec.Fields) {
			return ""
		}
		return strings.TrimSpace(rec.Fields[i])
	}

	row := Row{
		Line:         rec.Line,
		Description:  get(colDescription),
		Counterparty: get(colCounterparty),
		Ref:          get(colRef),
	}

	// Some banks put "date\ndocument number" in one cell.
	dateCell, extra, _ := strings.Cut(get(colDate), "\n")
	if row.Ref == "" {
		row.Ref = strings.TrimSpace(extra)
	}
	day, err := ParseDate(dateCell)
	if err != nil {
		return Row{}, err
	}
	row.OccurredAt = day

	amount, err := rowAmount(get(colAmount), get(colDebit), get(colCredit), cols)
	if err != nil {
		return Row{}, err
	}
	row.Amount = amount

	if row.Description == "" {
		return Row{}, errors.New("description is empty")
	}
	if row.Counterparty == "" {
		row.Counterparty = counterpartyFromText(row.Description, row.Amount)
	}
	if m := orderNumber.FindStringSubmatch(row.Description); m != nil {
		row.BankRef = m[1]
	}
	return row, nil
}

// orderNumber finds the bank's order number that Vietcombank statements put
// first in the description, "MBVCB.<order number>.". The transfer receipt
// emails carry the same number, so it ties a statement line to its email.
var orderNumber = regexp.MustCompile(`^MBVCB\.(\d+)\.`)

// transferText matches the words a bank writes for a transfer between
// accounts, as in Vietcombank statements:
// "CT tu <account> <SENDER> toi <account> <RECEIVER> tai <BANK>".
// The joining words are lower case and the names upper case, so the match is
// case-sensitive: a receiver named "NGUYEN VAN TAI" does not stop at "TAI".
var transferText = regexp.MustCompile(`CT tu \S+ (.+?) toi \S+ (.+?)(?: tai \S|$)`)

// counterpartyFromText returns the other side of a transfer described in the
// bank's own words: the receiver for money out, the sender for money in; ""
// when the text is not such a transfer. It fills in for a missing
// counterparty column, so that learned rules, which are keyed by
// counterparty, also work for those statements.
func counterpartyFromText(description string, amount int64) string {
	m := transferText.FindStringSubmatch(description)
	if m == nil {
		return ""
	}
	if amount < 0 {
		return strings.TrimSpace(m[2])
	}
	return strings.TrimSpace(m[1])
}

// rowAmount reads either a signed amount column or a debit/credit pair.
func rowAmount(amount, debit, credit string, cols [numColumns]int) (int64, error) {
	if cols[colAmount] >= 0 && cols[colDebit] < 0 && cols[colCredit] < 0 {
		v, err := ParseAmount(amount)
		if err != nil {
			return 0, err
		}
		if v == 0 {
			return 0, errors.New("amount is zero")
		}
		return v, nil
	}

	d, err := parseOptionalAmount(debit)
	if err != nil {
		return 0, fmt.Errorf("debit: %w", err)
	}
	c, err := parseOptionalAmount(credit)
	if err != nil {
		return 0, fmt.Errorf("credit: %w", err)
	}
	switch {
	case d != 0 && c != 0:
		return 0, errors.New("both debit and credit are set")
	case d != 0:
		return -abs(d), nil
	case c != 0:
		return abs(c), nil
	default:
		return 0, errors.New("debit and credit are both empty")
	}
}

func parseOptionalAmount(s string) (int64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	return ParseAmount(s)
}

// dateLayouts are tried in order. Go layouts are a sample date, 2 January 2006.
var dateLayouts = []string{"02/01/2006", "2/1/2006", "2006-01-02", "02-01-2006", "2-1-2006"}

// ParseDate reads a day written as dd/mm/yyyy (Vietnamese order) or yyyy-mm-dd.
func ParseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errors.New("date is empty")
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q is not dd/mm/yyyy or yyyy-mm-dd", s)
}

// ParseAmount reads a VND amount such as "1.250.000", "-1,250,000",
// "(45,000)", "1,250,000.00" or "45000 VND" into int64 without floating point.
// Dots and commas are thousand separators, except a final ".00"/",00",
// which must be zero because VND has no smaller unit.
func ParseAmount(s string) (int64, error) {
	orig := s
	s = strings.TrimSpace(s)
	upper := strings.ToUpper(s)
	for _, suffix := range []string{"VND", "VNĐ", "Đ", "₫"} {
		if strings.HasSuffix(upper, suffix) {
			s = strings.TrimSpace(s[:len(s)-len(suffix)])
			break
		}
	}
	s = strings.ReplaceAll(s, " ", "")

	neg := false
	switch {
	case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"):
		neg, s = true, s[1:len(s)-1]
	case strings.HasPrefix(s, "-"):
		neg, s = true, s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("amount %q is empty", orig)
	}

	// A last separator followed by 1-2 digits is a decimal part.
	if i := strings.LastIndexAny(s, ".,"); i >= 0 && len(s)-i-1 <= 2 && len(s)-i-1 > 0 {
		if strings.Trim(s[i+1:], "0") != "" {
			return 0, fmt.Errorf("amount %q has a fraction of a đồng", orig)
		}
		s = s[:i]
	}

	digits, err := stripThousands(s)
	if err != nil {
		return 0, fmt.Errorf("amount %q: %w", orig, err)
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q is not a whole number", orig)
	}
	if neg {
		v = -v
	}
	return v, nil
}

// stripThousands removes thousand separators after checking the grouping:
// one separator kind, 1-3 digits first, then groups of exactly 3.
func stripThousands(s string) (string, error) {
	sep := ""
	switch {
	case strings.Contains(s, ".") && strings.Contains(s, ","):
		return "", errors.New("mixes '.' and ',' as thousand separators")
	case strings.Contains(s, "."):
		sep = "."
	case strings.Contains(s, ","):
		sep = ","
	default:
		return s, onlyDigits(s)
	}

	groups := strings.Split(s, sep)
	for i, g := range groups {
		if (i == 0 && (len(g) < 1 || len(g) > 3)) || (i > 0 && len(g) != 3) {
			return "", errors.New("thousand separators are misplaced")
		}
		if err := onlyDigits(g); err != nil {
			return "", err
		}
	}
	return strings.Join(groups, ""), nil
}

func onlyDigits(s string) error {
	if s == "" {
		return errors.New("no digits")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return fmt.Errorf("unexpected character %q", r)
		}
	}
	return nil
}

func isBlank(fields []string) bool {
	for _, f := range fields {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, " "+w+" ") {
			return true
		}
	}
	return false
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
