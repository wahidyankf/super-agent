package mcp

import (
	"encoding/json"
	"unicode/utf8"
)

// fitRows returns the longest prefix of rows whose answer fits within pageCap bytes. render builds the answer from
// the kept rows and the truncated flag, so the flag is counted in the size. truncated is true when a row was left out.
// An answer that cannot be encoded is an error, because a server answer is always plain data.
func fitRows[T any](rows []T, render func(kept []T, truncated bool) any) ([]T, bool, error) {
	for count := len(rows); count >= 0; count-- {
		truncated := count < len(rows)
		raw, err := json.Marshal(render(rows[:count], truncated))
		if err != nil {
			return nil, false, err //nolint:wrapcheck // fitPlainRows panics with this error as it is; its type is what the log names.
		}
		if len(raw) <= pageCap {
			return rows[:count], truncated, nil
		}
	}
	return nil, len(rows) > 0, nil
}

// fitPlainRows is fitRows for rows that hold only strings and string lists, which always encode. An encoding failure
// there is a broken invariant, so it fails loudly: the call panics, and the tool handler's guard turns the panic into the
// unexpected error without its text.
func fitPlainRows[T any](rows []T, render func(kept []T, truncated bool) any) ([]T, bool) {
	kept, truncated, err := fitRows(rows, render)
	if err != nil {
		panic(err)
	}
	return kept, truncated
}

// fitsCap reports whether the JSON answer of v is within pageCap bytes.
func fitsCap(v any) bool {
	raw, err := json.Marshal(v)
	return err == nil && len(raw) <= pageCap
}

// cutToCap returns one object cut to the cap. wrap builds the answer that the object sits in, so the
// size is the size of the whole answer. Every string longer than the largest limit that still fits is cut to that limit,
// on a character boundary, and the object keeps its shape. When no cut makes it fit, only its scalar fields are kept. The
// caller sets the truncated flag.
func cutToCap(row map[string]any, wrap func(map[string]any) any) (map[string]any, bool) {
	if fitsCap(wrap(row)) {
		return row, false
	}
	best := -1
	low, high := 0, longestString(row)
	for low <= high {
		mid := int(uint(low+high) >> 1)
		//nolint:errcheck,forcetypeassert // cutStrings keeps the shape of its input, so a map comes back as a map.
		if fitsCap(wrap(cutStrings(row, mid).(map[string]any))) {
			best = mid
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	if best >= 0 {
		//nolint:errcheck,forcetypeassert // cutStrings keeps the shape of its input, so a map comes back as a map.
		return cutStrings(row, best).(map[string]any), true
	}
	return scalarsOf(row), true
}

// cutStrings returns a copy of v in which every string is cut to at most limit bytes, on a character boundary.
func cutStrings(value any, limit int) any {
	switch typed := value.(type) {
	case string:
		return cutText(typed, limit)
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, item := range typed {
			out[k] = cutStrings(item, limit)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = cutStrings(item, limit)
		}
		return out
	}
	return value
}

// cutText cuts s to at most limit bytes without splitting a character.
func cutText(str string, limit int) string {
	if len(str) <= limit {
		return str
	}
	end := limit
	for end > 0 && !utf8.RuneStart(str[end]) {
		end--
	}
	return str[:end]
}

// longestString returns the length in bytes of the longest string under v.
func longestString(v any) int {
	switch typed := v.(type) {
	case string:
		return len(typed)
	case map[string]any:
		n := 0
		for _, item := range typed {
			n = max(n, longestString(item))
		}
		return n
	case []any:
		n := 0
		for _, item := range typed {
			n = max(n, longestString(item))
		}
		return n
	}
	return 0
}

// scalarsOf returns the fields of an object whose value is a scalar, which is the smallest object a row can be cut to.
func scalarsOf(row map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range row {
		switch v.(type) {
		case map[string]any, []any:
			continue
		}
		out[k] = v
	}
	return out
}
