package server

import (
	"regexp"
	"strings"
)

// A spreadsheet extracted for the knowledge base (extract_text of XLSX) is
// "## sheet" followed by rows of "A1: value | B1: value". With
// records=table_rows the core stores each data row as its own memory card:
// the header row names the fields, the first non-empty field is the title.
// No model request reads or rewrites the rows.
const memoryTableCardLimit = 5000

var memoryTableCell = regexp.MustCompile(`^([A-Z]{1,3})([0-9]+): ?(.*)$`)

type memoryTableCard struct {
	title, content string
}

func memoryTableCards(text string) []memoryTableCard {
	cards := []memoryTableCard{}
	var header map[string]string
	sheet := ""
	type cell struct{ column, value string }
	flush := func(row []cell) {
		if len(row) == 0 {
			return
		}
		if header == nil {
			header = map[string]string{}
			for _, c := range row {
				header[c.column] = strings.Join(strings.Fields(c.value), " ")
			}
			return
		}
		lines, title := []string{}, ""
		for _, c := range row {
			value := strings.TrimSpace(c.value)
			if value == "" {
				continue
			}
			name := header[c.column]
			if name == "" {
				name = c.column
			}
			if title == "" {
				title = strings.Join(strings.Fields(value), " ")
			}
			lines = append(lines, name+": "+value)
		}
		if title == "" {
			return
		}
		if sheet != "" {
			lines = append(lines, "Лист: "+sheet)
		}
		cards = append(cards, memoryTableCard{title: bounded(title, 300), content: strings.Join(lines, "\n")})
	}
	var row []cell
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			flush(row)
			row, header, sheet = nil, nil, strings.TrimSpace(line[3:])
			continue
		}
		for i, field := range strings.Split(line, " | ") {
			match := memoryTableCell.FindStringSubmatch(field)
			switch {
			case match != nil && i == 0:
				// A line that starts with a cell starts the next row.
				flush(row)
				row = []cell{{column: match[1], value: match[3]}}
			case match != nil:
				row = append(row, cell{column: match[1], value: match[3]})
			case len(row) > 0 && i == 0:
				// A cell value with a line break continues the previous cell.
				row[len(row)-1].value += "\n" + field
			case len(row) > 0:
				row[len(row)-1].value += " | " + field
			}
		}
	}
	flush(row)
	return cards
}
