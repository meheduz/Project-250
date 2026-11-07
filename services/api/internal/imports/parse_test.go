package imports

import (
	"strings"
	"testing"
)

var testColumns = []Column{{Name: "code", Required: true}, {Name: "name", Required: true}, {Name: "school_code"}}

func TestParse(t *testing.T) {
	rows, err := parse([]byte("\xEF\xBB\xBFCode, Name ,school code\r\nCSE,\"Computer Science, Engineering\",ENG\r\n\r\n,,\nEEE,Electrical,\n"), testColumns)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows (blank lines skipped), got %d", len(rows))
	}
	if rows[0].Text("name") != "Computer Science, Engineering" || rows[0].Text("school_code") != "ENG" || rows[0].Line != 2 {
		t.Fatalf("unexpected first row: %+v", rows[0])
	}
	if rows[1].Line != 5 || rows[1].Text("school_code") != "" {
		t.Fatalf("unexpected second row: %+v", rows[1])
	}
}

func TestParseRejectsBadFiles(t *testing.T) {
	for name, input := range map[string]string{
		"empty":          "",
		"header only":    "code,name\n",
		"unknown column": "code,name,colour\nA,B,red\n",
		"missing column": "code\nA\n",
		"duplicate":      "code,name,code\nA,B,C\n",
		"extra values":   "code,name\nA,B,C\n",
		"bad quotes":     "code,name\n\"A,B\n",
	} {
		if _, err := parse([]byte(input), testColumns); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	_, err := parse([]byte("code,name,colour\nA,B,red\n"), testColumns)
	if !strings.Contains(err.Error(), "code, name, school_code") {
		t.Errorf("unknown column error should list the expected columns: %v", err)
	}
	big := "code,name\n" + strings.Repeat("A,B\n", MaxRows+1)
	if _, err := parse([]byte(big), testColumns); err == nil {
		t.Error("expected a row limit error")
	}
}

func TestRowValues(t *testing.T) {
	row := Row{values: map[string]string{"n": "12", "bad": "x", "yes": "Yes", "no": ""}}
	if v, err := row.Int("n", 0); err != nil || v != 12 {
		t.Fatalf("Int: %v %v", v, err)
	}
	if v, _ := row.Int("missing", 8); v != 8 {
		t.Fatal("Int should use the fallback when empty")
	}
	if _, err := row.Int("bad", 0); err == nil {
		t.Fatal("Int accepted a non-number")
	}
	if v, _ := row.Bool("yes"); !v {
		t.Fatal("Bool should accept Yes")
	}
	if v, _ := row.Bool("no"); v {
		t.Fatal("empty Bool should be false")
	}
	if _, err := row.Bool("bad"); err == nil {
		t.Fatal("Bool accepted x")
	}
}

func TestSafeRowStopsFormulas(t *testing.T) {
	got := safeRow([]string{"=HYPERLINK(\"http://evil\")", "+1", "-2", "@SUM(A1)", "Room 1", ""})
	want := []string{"'=HYPERLINK(\"http://evil\")", "'+1", "'-2", "'@SUM(A1)", "Room 1", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cell %d: expected %q, got %q", i, want[i], got[i])
		}
	}
}
