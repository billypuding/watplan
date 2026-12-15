package wat

import (
	"strings"
	"unicode"
)

type abbrEvidence struct {
	leading int
	other   int
	bold    bool
}

func collectEvidence(grid [][]Cell, legendCol int) map[string]*abbrEvidence {
	out := make(map[string]*abbrEvidence)
	for _, row := range grid {
		for _, cell := range row {
			if cell.Col < firstWeekCol || cell.Col >= legendCol || cell.Text == "" {
				continue
			}
			for i, f := range collectFields(cell.Node) {
				key := normKey(f.text)
				if key == "" {
					continue
				}
				ev := out[key]
				if ev == nil {
					ev = &abbrEvidence{}
					out[key] = ev
				}
				if f.bold {
					ev.bold = true
				}
				if i == 0 {
					ev.leading++
				} else {
					ev.other++
				}
			}
		}
	}
	return out
}

type subjectPeople map[string]map[string][]string

func (sp subjectPeople) add(subject, typ, name string) {
	if sp[subject] == nil {
		sp[subject] = make(map[string][]string)
	}
	typ = strings.ToLower(typ)
	sp[subject][typ] = appendUnique(sp[subject][typ], name)
	sp[subject][""] = appendUnique(sp[subject][""], name)
}

func buildLegend(grid [][]Cell, legendCol int, evidence map[string]*abbrEvidence) (map[string]string, map[string]string, map[string]map[string]string, map[string][]string, subjectPeople) {
	subjects := make(map[string]string)
	teachers := make(map[string]string)
	subjectTeachers := make(map[string]map[string]string)
	legendTeachers := make(map[string][]string)
	people := make(subjectPeople)

	var currentSubject string
	var spanName string
	spanEnd := -1

	for _, row := range grid {
		var abbr, name string
		rowIndex := -1

		for _, cell := range row {
			rowIndex = cell.Row
			if cell.Col == legendCol {
				abbr = cleanText(cell.Text)
			} else if cell.Col == legendCol+1 {
				name = cleanText(cell.Text)
				if cell.RowSpan > 1 {
					spanName, spanEnd = name, cell.Row+cell.RowSpan
				}
			}
		}
		if name == "" && abbr != "" && rowIndex >= 0 && rowIndex < spanEnd {
			name = spanName
		}

		if abbr == "" || name == "" || abbr == "&nbsp" {
			if abbr == "" && name != "" && currentSubject != "" && (isTeacherName(name) || looksLikePersonName(name)) {
				legendTeachers[currentSubject] = appendUnique(legendTeachers[currentSubject], name)
				people.add(currentSubject, "", name)
			}
			continue
		}

		parts := strings.Fields(abbr)
		if len(parts) >= 2 && isTypeToken(parts[0]) && isNumeric(parts[1]) {
			classType := typeKey(parts[0])
			if currentSubject != "" && name != "" {
				if subjectTeachers[currentSubject] == nil {
					subjectTeachers[currentSubject] = make(map[string]string)
				}
				subjectTeachers[currentSubject][classType] = name
				teachers[abbr] = name
				if isTeacherName(name) || looksLikePersonName(name) {
					people.add(currentSubject, classType, name)
				}
			}
			continue
		}

		if isTeacherEntry(abbr, name, evidence) {
			teachers[abbr] = name
			if currentSubject != "" {
				people.add(currentSubject, "", name)
			}
		} else {
			currentSubject = abbr
			subjects[abbr] = name
		}
	}

	return subjects, teachers, subjectTeachers, legendTeachers, people
}

func legendNames(grid [][]Cell, legendCol int) []string {
	var out []string
	for _, row := range grid {
		for _, cell := range row {
			if cell.Col != legendCol+1 {
				continue
			}
			if name := cleanText(cell.Text); name != "" && (isTeacherName(name) || looksLikePersonName(name)) {
				out = appendUnique(out, name)
			}
		}
	}
	return out
}

func isTypeToken(s string) bool {
	return typeKey(s) != ""
}

func isNumeric(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
