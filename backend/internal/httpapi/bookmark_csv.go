package httpapi

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"strings"
)

// bookmarkCSVEntry is one usable row of the additional bookmark CSV.
type bookmarkCSVEntry struct {
	Line int
	Name string
	URL  string
}

// UID is stable across edits elsewhere in the CSV: it depends only on the row's name and URL.
func (e bookmarkCSVEntry) UID() string {
	sum := sha256.Sum256([]byte("bookmark-csv\x00" + e.Name + "\x00" + e.URL))
	return hex.EncodeToString(sum[:])
}

// bookmarkCSVSkip reports a CSV row that was ignored and why.
type bookmarkCSVSkip struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// parseBookmarkCSV reads `"name","URL"` rows one line at a time, so a malformed
// row is skipped and reported instead of hiding every row after it.
// Blank lines and lines starting with # are ignored. A row with more than two
// fields (an unquoted comma in the name) uses the last field as the URL and
// the text before it as the name. Trailing empty fields are ignored. Exact duplicates are reported once as skipped.
func parseBookmarkCSV(content string) ([]bookmarkCSVEntry, []bookmarkCSVSkip) {
	entries := make([]bookmarkCSVEntry, 0)
	skipped := make([]bookmarkCSVSkip, 0)
	seen := make(map[string]int)

	for i, raw := range strings.Split(content, "\n") {
		line := i + 1
		text := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}

		reader := csv.NewReader(strings.NewReader(text))
		reader.FieldsPerRecord = -1
		reader.LazyQuotes = true
		reader.TrimLeadingSpace = true
		record, err := reader.Read()
		if err != nil {
			skipped = append(skipped, bookmarkCSVSkip{Line: line, Reason: "invalid CSV"})
			continue
		}
		if len(record) < 2 {
			skipped = append(skipped, bookmarkCSVSkip{Line: line, Reason: "expected \"name\",\"URL\""})
			continue
		}

		// Ignore trailing empty fields, e.g. a trailing comma after the URL.
		for len(record) > 2 && strings.TrimSpace(record[len(record)-1]) == "" {
			record = record[:len(record)-1]
		}

		url := strings.TrimSpace(record[len(record)-1])
		name := strings.TrimSpace(record[0])
		if len(record) > 2 && url != "" {
			// Unquoted comma in the name: keep everything before the URL verbatim.
			before := text[:strings.LastIndex(text, url)]
			name = strings.Trim(strings.TrimRight(before, " \t\","), `" `)
		}
		if url == "" {
			skipped = append(skipped, bookmarkCSVSkip{Line: line, Reason: "missing URL"})
			continue
		}

		entry := bookmarkCSVEntry{Line: line, Name: name, URL: url}
		if first, ok := seen[entry.UID()]; ok {
			skipped = append(skipped, bookmarkCSVSkip{Line: line, Reason: fmt.Sprintf("duplicate of line %d", first)})
			continue
		}
		seen[entry.UID()] = line
		entries = append(entries, entry)
	}

	return entries, skipped
}
