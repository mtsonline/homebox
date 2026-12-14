package v1

import (
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"
)

func queryUUIDList(params url.Values, key string) []uuid.UUID {
	return lo.FilterMap(params[key], func(id string, _ int) (uuid.UUID, bool) {
		uid, err := uuid.Parse(id)
		return uid, err == nil
	})
}

func queryIntOrNegativeOne(s string) int {
	i, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return i
}

// queryTime parses an RFC 3339 time or a YYYY-MM-DD date (UTC midnight).
// Anything else yields the zero time, which callers treat as "no filter".
func queryTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t
	}
	return time.Time{}
}

func queryBool(s string) bool {
	b, err := strconv.ParseBool(s)
	if err != nil {
		return false
	}
	return b
}
