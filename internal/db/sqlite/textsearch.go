package sqlite

import (
	"database/sql/driver"
	"fmt"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	sqliteDriver "modernc.org/sqlite"
)

func init() {
	sqliteDriver.MustRegisterDeterministicScalarFunction("unicode_fold", 1, unicodeFoldSQL)
}

func foldSearchText(s string) string {
	return cases.Fold().String(norm.NFC.String(s))
}

func unicodeFoldSQL(_ *sqliteDriver.FunctionContext, args []driver.Value) (driver.Value, error) {
	if args[0] == nil {
		return nil, nil
	}
	return foldSearchText(sqlValueString(args[0])), nil
}

func sqlValueString(v driver.Value) string {
	switch v := v.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}
