package db

import (
	"fmt"
	"time"
)

const timeFormat = "2006-01-02 15:04:05"

// utcDatetime returns a SQL expression that renders a Navidrome timestamp column as UTC text matching timeFormat.
// Navidrome v0.66.0 and later store INTEGER Unix milliseconds, earlier versions store text.
func utcDatetime(column string) string {
	return fmt.Sprintf(
		"CASE typeof(%[1]v) WHEN 'integer' THEN datetime(%[1]v / 1000, 'unixepoch') ELSE datetime(%[1]v) END",
		column)
}

// timestampScanner scans a Navidrome timestamp in either storage format. NULL, an empty time, becomes the zero time.
type timestampScanner struct {
	destination *time.Time
}

func (ts timestampScanner) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*ts.destination = time.Time{}
	case int64:
		*ts.destination = time.UnixMilli(v).UTC()
	case time.Time:
		*ts.destination = v
	default:
		return fmt.Errorf("unsupported timestamp type %T", value)
	}
	return nil
}
