package routine

import (
	"bytes"
	"fmt"
	"strings"
)

// The PDF is written by hand rather than with a library: a one-page table in
// the standard Helvetica fonts needs no embedded font and no dependency.
// Those fonts only cover Latin text, so other characters print as "?".

// helvetica holds the widths, in thousandths of the font size, of the
// printable ASCII characters from space (32) to tilde (126).
var helvetica = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

// latin keeps printable ASCII and replaces anything else with "?".
func latin(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r >= 32 && r <= 126 {
			out.WriteRune(r)
		} else {
			out.WriteByte('?')
		}
	}
	return out.String()
}

// textWidth is text's width in points; bold text is taken as slightly wider,
// which only errs towards shortening it sooner.
func textWidth(text string, size float64, bold bool) float64 {
	total := 0
	for i := 0; i < len(text); i++ {
		total += helvetica[text[i]-32]
	}
	width := float64(total) * size / 1000
	if bold {
		width *= 1.07
	}
	return width
}

// fit shortens text with "..." until it is at most width points wide.
func fit(text string, size, width float64, bold bool) string {
	text = latin(text)
	if textWidth(text, size, bold) <= width {
		return text
	}
	for len(text) > 0 && textWidth(text+"...", size, bold) > width {
		text = text[:len(text)-1]
	}
	return strings.TrimRight(text, " ") + "..."
}

func escape(text string) string {
	return strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(text)
}

type canvas struct{ ops bytes.Buffer }

// line is one line of text in a table cell.
type line struct {
	text string
	bold bool
}

func (c *canvas) text(x, y, size float64, bold bool, text string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(&c.ops, "BT /%s %.1f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, y, escape(text))
}

func (c *canvas) centred(x, width, y, size float64, bold bool, text string) {
	text = fit(text, size, width-4, bold)
	c.text(x+(width-textWidth(text, size, bold))/2, y, size, bold, text)
}

func (c *canvas) rect(x, y, width, height float64, fill float64) {
	fmt.Fprintf(&c.ops, "%.2f g %.2f %.2f %.2f %.2f re f 0 g\n", fill, x, y, width, height)
}

func (c *canvas) stroke(x, y, width, height float64) {
	fmt.Fprintf(&c.ops, "0.5 w %.2f %.2f %.2f %.2f re S\n", x, y, width, height)
}

// PDF draws the routine as a one-page landscape A4 table.
func PDF(r Routine) []byte {
	const (
		pageWidth, pageHeight = 842.0, 595.0
		margin                = 36.0
		dayColumn             = 78.0
		headerHeight          = 30.0
	)
	var c canvas
	top := pageHeight - margin
	c.text(margin, top-16, 16, true, fit("Weekly routine: "+r.Section.Label, 16, pageWidth-2*margin, true))
	var parts []string
	for _, part := range []string{r.Section.Department, r.Section.Program, r.Term.Name} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	c.text(margin, top-34, 10, false, fit(strings.Join(parts, " - "), 10, pageWidth-2*margin, false))
	tableTop := top - 52

	if len(r.Days) == 0 {
		c.text(margin, tableTop-20, 11, false, "No classes are scheduled for this section in the published timetable.")
	} else {
		columns := len(r.Periods)
		periodWidth := (pageWidth - 2*margin - dayColumn) / float64(columns)
		available := tableTop - margin - 24 - headerHeight
		rowHeight := available / float64(len(r.Days))
		if rowHeight > 70 {
			rowHeight = 70
		}
		size := 8.5
		if periodWidth < 70 {
			size = 7
		}

		// Header row.
		y := tableTop - headerHeight
		c.rect(margin, y, pageWidth-2*margin, headerHeight, 0.9)
		c.stroke(margin, y, dayColumn, headerHeight)
		c.centred(margin, dayColumn, y+headerHeight/2-3, 9, true, "Day / Time")
		for i, period := range r.Periods {
			x := margin + dayColumn + float64(i)*periodWidth
			c.stroke(x, y, periodWidth, headerHeight)
			c.centred(x, periodWidth, y+headerHeight/2-3, size+0.5, true, Clock(period.Start)+" - "+Clock(period.End))
		}

		for _, day := range r.Days {
			y -= rowHeight
			c.rect(margin, y, dayColumn, rowHeight, 0.96)
			c.stroke(margin, y, dayColumn, rowHeight)
			c.centred(margin, dayColumn, y+rowHeight/2-3, 9.5, true, day.Name)
			for i, cell := range day.Cells {
				x := margin + dayColumn + float64(i)*periodWidth
				c.stroke(x, y, periodWidth, rowHeight)
				if len(cell) == 0 {
					continue
				}
				var lines []line
				for _, entry := range cell {
					lines = append(lines, line{entry.CourseCode, true}, line{entry.RoomCode, false}, line{entry.Teacher, false})
				}
				lineHeight := size + 2
				fits := int((rowHeight - 6) / lineHeight)
				if len(lines) > fits {
					lines = lines[:fits]
				}
				start := y + rowHeight/2 + float64(len(lines))*lineHeight/2 - size
				for j, item := range lines {
					c.centred(x, periodWidth, start-float64(j)*lineHeight, size, item.bold, item.text)
				}
			}
		}
	}
	footer := "Published " + r.PublishedAt.Format("2 Jan 2006") + ". Generated by CampusFlow; check the website for later changes."
	c.text(margin, margin-14, 8, false, footer)
	return document(pageWidth, pageHeight, c.ops.Bytes())
}

// document wraps one page's content stream in a complete PDF file.
func document(width, height float64, content []byte) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>", width, height),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}
