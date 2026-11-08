// Package imports loads academic structure, rooms, people and offerings from
// CSV files, such as exports from a student information system, and exports
// published timetables back as CSV. An import is all or nothing: every row is
// checked, and nothing is saved unless every row is valid.
package imports

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// MaxRows bounds one import; split larger files.
const MaxRows = 5000

// MaxErrors stops reporting after this many row errors.
const MaxErrors = 100

// Column is one CSV column a kind of import reads.
type Column struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Hint     string `json:"hint"`
}

// Row is one data line, by lower-case column name.
type Row struct {
	Line   int
	values map[string]string
}

// Text is a column's trimmed value ("" when absent).
func (r Row) Text(name string) string { return r.values[name] }

// Int parses an optional integer column, using fallback when empty.
func (r Row) Int(name string, fallback int) (int, error) {
	raw := r.Text(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number, got %q", name, raw)
	}
	return value, nil
}

// Bool parses an optional yes/no column.
func (r Row) Bool(name string) (bool, error) {
	switch strings.ToLower(r.Text(name)) {
	case "", "no", "n", "false", "0":
		return false, nil
	case "yes", "y", "true", "1":
		return true, nil
	default:
		return false, fmt.Errorf("%s must be yes or no, got %q", name, r.Text(name))
	}
}

// parse reads CSV with a header row. It accepts a UTF-8 byte order mark
// (Excel writes one), ignores blank lines, and rejects columns it does not
// know so that a misspelt header is not silently ignored.
func parse(data []byte, columns []Column) ([]Row, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, errors.New("the file is empty")
	}
	if err != nil {
		return nil, fmt.Errorf("the file is not valid CSV: %w", err)
	}
	known := map[string]bool{}
	for _, column := range columns {
		known[column.Name] = true
	}
	names := make([]string, len(header))
	seen := map[string]bool{}
	for i, raw := range header {
		name := strings.ToLower(strings.TrimSpace(raw))
		name = strings.ReplaceAll(name, " ", "_")
		if !known[name] {
			return nil, fmt.Errorf("unknown column %q; expected %s", raw, columnList(columns))
		}
		if seen[name] {
			return nil, fmt.Errorf("column %q appears twice", raw)
		}
		seen[name] = true
		names[i] = name
	}
	for _, column := range columns {
		if column.Required && !seen[column.Name] {
			return nil, fmt.Errorf("missing required column %q", column.Name)
		}
	}
	var rows []Row
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var parseErr *csv.ParseError
			if errors.As(err, &parseErr) {
				return nil, fmt.Errorf("line %d is not valid CSV: %v", parseErr.StartLine, parseErr.Err)
			}
			return nil, fmt.Errorf("the file is not valid CSV: %w", err)
		}
		line, _ := reader.FieldPos(0)
		if len(record) > len(names) {
			return nil, fmt.Errorf("line %d has %d values but the header has %d columns", line, len(record), len(names))
		}
		row := Row{Line: line, values: map[string]string{}}
		blank := true
		for i, value := range record {
			value = strings.TrimSpace(value)
			if value != "" {
				blank = false
			}
			row.values[names[i]] = value
		}
		if blank {
			continue
		}
		rows = append(rows, row)
		if len(rows) > MaxRows {
			return nil, fmt.Errorf("more than %d rows; split the file", MaxRows)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("the file has a header but no data rows")
	}
	return rows, nil
}

// missing returns an error naming the first required column that is empty.
func missing(row Row, columns []Column) error {
	for _, column := range columns {
		if column.Required && row.Text(column.Name) == "" {
			return fmt.Errorf("%s is required", column.Name)
		}
	}
	return nil
}

func columnList(columns []Column) string {
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// Template is a CSV header line for columns.
func Template(columns []Column) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name)
	}
	_ = w.Write(names)
	w.Flush()
	return b.String()
}
