package postgresql

import "strings"

const uniqueViolationSQLState = "23505"

// IsUniqueViolation reports Postgres unique_violation (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), uniqueViolationSQLState)
}
