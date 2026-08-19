package postgresql

import "strings"

const uniqueViolationSQLState = "23505"
const foreignKeyViolationSQLState = "23503"

// IsUniqueViolation reports Postgres unique_violation (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), uniqueViolationSQLState)
}

// IsForeignKeyViolation reports Postgres foreign_key_violation (SQLSTATE 23503).
func IsForeignKeyViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), foreignKeyViolationSQLState)
}
