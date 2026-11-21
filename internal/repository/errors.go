package repository

// This file is written by hand; sqlc only overwrites the files it generates.

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

// mysqlDuplicateEntry is MySQL error 1062 (ER_DUP_ENTRY): a UNIQUE key was violated.
const mysqlDuplicateEntry = 1062

// IsDuplicateKey reports whether err is a UNIQUE key violation.
// It keeps the MySQL driver out of the service package.
func IsDuplicateKey(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == mysqlDuplicateEntry
}
