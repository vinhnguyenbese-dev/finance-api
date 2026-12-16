package service

import "errors"

// Business errors. Callers check them with errors.Is; the HTTP layer maps
// each one to a status code. Database failures are wrapped with %w instead.
var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidAmount      = errors.New("amount must not be zero")
	ErrInvalidDate        = errors.New("occurred_at is required")
	ErrInvalidDescription = errors.New("description is required")
	ErrInvalidSource      = errors.New("source must be manual, csv or xlsx")
	ErrUnknownCategory    = errors.New("unknown category")
	ErrDuplicate          = errors.New("transaction already imported")
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidNote        = errors.New("note must be at most 255 characters")
	ErrInvalidSplit       = errors.New("split parts must be positive, at most 5, and add up to less than the amount")
	ErrInvalidDebt        = errors.New("debt needs a lender of at most 100 characters, a positive principal and a date")
	ErrInvalidPayment     = errors.New("payment must be positive and at most what is still owed")
	ErrNoDebtPart         = errors.New("transaction has no unused debt part this large")
	ErrPaymentExists      = errors.New("transaction already pays this debt")
	ErrInvalidFund        = errors.New("fund needs a name of at most 100 characters")
	ErrFundExists         = errors.New("fund already exists")
	ErrInvalidDeposit     = errors.New("deposit must be positive and dated")
	ErrNoInvestPart       = errors.New("transaction has no unused invest part this large")
	ErrDepositExists      = errors.New("transaction already goes to this fund")
)
