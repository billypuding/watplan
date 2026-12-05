package wat

import (
	"bytes"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/billypuding/watplan/internal/model"
)

func parseWLOFixture(t *testing.T) []eventView {
	t.Helper()
	f, err := os.Open("testdata/plan_wlo.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	events, err := ParsePlan(f, 2026)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]eventView, len(events))
	for i, e := range events {
		out[i] = eventView{e.Date + " " + e.Start, e.Subject, e.Type, e.Teacher, e.Room}
	}
	return out
}

type eventView struct{ when, subject, typ, teacher, room string }

func TestPlansoftWLOCells(t *testing.T) {
	events := parseWLOFixture(t)
	if len(events) < 250 {
		t.Fatalf("zajęć %d", len(events))
	}
	want := map[string]eventView{
		"2026-10-01 08:00": {"", "Wychowanie fizyczne", "ćwiczenia", "mgr Czajko Zdzisław", ""},
		"2026-10-01 11:40": {"", "Topografia wojskowa", "wykład", "mgr inż. Oleksiak Marek", "111 58"},
		"2026-10-02 09:50": {"", "Wprowadzenie do studiowania", "wykład", "dr Łakoma Ewa", "aula/ 135"},
		"2026-10-02 13:30": {"", "Podstawy grafiki inżynierskiej", "wykład", "dr hab. inż. (prof. ucz.) Hutsaylyuk Volodymyr", "301/ S"},
		"2026-10-05 09:50": {"", "Język angielski", "ćwiczenia", "", "128 K ; 127 K ; 126 K ; 125 K ; 124 K ; 122 K ; 121 K ; 120 K"},
	}
	found := 0
	for _, e := range events {
		w, ok := want[e.when]
		if !ok || e.subject != w.subject {
			continue
		}
		found++
		if e.typ != w.typ || e.teacher != w.teacher || e.room != w.room {
			t.Errorf("%s %s: %+v, chcę %+v", e.when, e.subject, e, w)
		}
	}
	if found != len(want) {
		t.Fatalf("znaleziono %d z %d oczekiwanych zajęć", found, len(want))
	}
}

func TestPlansoftWLONoGroupsInFields(t *testing.T) {
	group := regexp.MustCompile(`(?i)WLO\\d\\d|\\dPL/\\d+KP`)
	for _, e := range parseWLOFixture(t) {
		if group.MatchString(e.room) || group.MatchString(e.teacher) || group.MatchString(e.subject) {
			t.Errorf("%s: lista grup w polach: %+v", e.when, e)
		}
		if strings.HasSuffix(e.subject, ")") && strings.Contains(e.subject, "(") && e.typ == "" {
			t.Errorf("%s: nierozdzielony przedmiot i rodzaj: %q", e.when, e.subject)
		}
		if regexp.MustCompile(`^T\\d`).MatchString(e.room) {
			t.Errorf("%s: znacznik turnusu jako sala: %q", e.when, e.room)
		}
	}
}

func TestAbbreviationMatching(t *testing.T) {
	ix := newTeacherIndex(map[string]string{
		"a": "mgr Czajko Zdzisław", "b": "mgr inż. Oleksiak Marek", "c": "dr Łakoma Ewa",
		"d": "dr hab. inż.(prof. ucz.) Wysocki Józef", "e": "dr hab. inż. (prof. ucz.) Wysocki Józef",
		"f": "dr Klimek Krzysztof", "g": "dr Klimczak Anna",
	})
	for abbr, want := range map[string]string{
		"ZCzajko": "mgr Czajko Zdzisław",
		"OleM":    "mgr inż. Oleksiak Marek",
		"Ł.E.":    "dr Łakoma Ewa",
		"Wys.J":   "dr hab. inż. (prof. ucz.) Wysocki Józef",
		"Klim":    "",
		"Klimek":  "dr Klimek Krzysztof",
		"XyZ":     "",
	} {
		got, _ := ix.byAbbreviation(abbr)
		if got != want {
			t.Errorf("%q → %q, chcę %q", abbr, got, want)
		}
	}
}

func TestWLOTeachersResolvedFromWholeLegend(t *testing.T) {
	short := regexp.MustCompile(`^[\p{L}.]{1,7}$`)
	names := map[string]bool{}
	left := map[string]bool{}
	for _, e := range parseWLOFixture(t) {
		names[e.teacher] = true
		if short.MatchString(e.teacher) {
			left[e.teacher] = true
		}
	}
	for _, want := range []string{
		"mgr inż. Żentara Tomasz",
		"dr hab. inż.(prof. ucz.) Wysocki Józef",
		"ppłk mgr inż. Świętochowski Mieczysław",
		"ppłk rez. mgr Czarnecki Jarosław",
		"ppłk rez. mgr Pytlos Dariusz",
	} {
		if !names[want] {
			t.Errorf("brak wykładowcy %q", want)
		}
	}
	delete(left, "Mak")
	if len(left) > 0 {
		t.Errorf("nierozwinięte skróty: %v", left)
	}
}

func TestLooseAbbreviationNeedsUniquePerson(t *testing.T) {
	ix := newTeacherIndex(nil)
	ix.names = []string{"dr hab. inż. Marczyk Maciej", "mgr inż. Oleksiak Marek", "ppłk rez. mgr Czarnecki Jarosław"}
	for abbr, want := range map[string]string{
		"Czr":  "ppłk rez. mgr Czarnecki Jarosław",
		"Mak":  "",
		"OleM": "mgr inż. Oleksiak Marek",
	} {
		if got, _ := ix.byAbbreviation(abbr); got != want {
			t.Errorf("%q → %q, chcę %q", abbr, got, want)
		}
	}
}

func TestSegmentAbbreviations(t *testing.T) {
	ix := newTeacherIndex(nil)
	ix.names = []string{
		"dr Bryczek-Wróbel Patrycja", "dr Zalewska Joanna", "dr Zalewski Marek",
		"mgr Kurzela Anna", "mgr Zeneli Andi", "dr Matusiak-Krawczyk Ewa",
		"dr Bajor Wiesław", "dr Bajor Paweł",
	}
	for abbr, want := range map[string]string{
		"Bwp":     "dr Bryczek-Wróbel Patrycja",
		"Zalj":    "dr Zalewska Joanna",
		"Zal":     "",
		"Matkraw": "dr Matusiak-Krawczyk Ewa",
		"Bw":      "",
		"Pbw":     "",
	} {
		if got, _ := ix.byAbbreviation(abbr); got != want {
			t.Errorf("%q → %q, chcę %q", abbr, got, want)
		}
	}
	if got := ix.byAbbreviations("", "", "Ku.A; Ze.And", nil); got != "mgr Kurzela Anna, mgr Zeneli Andi" {
		t.Errorf("dwie osoby → %q", got)
	}
	if got := ix.byAbbreviations("", "", "Ku.A; Xx", nil); got != "mgr Kurzela Anna, Xx" {
		t.Errorf("jedna nieznana → %q", got)
	}
}

func TestDirectoryResolvesSemicolonPairs(t *testing.T) {
	d := NewDirectory([]string{"mgr Kurzela Anna", "mgr Zeneli Andi"})
	events, n := ResolveTeachers([]model.Event{{Teacher: "Ku.A; Ze.And"}}, d)
	if n != 1 || events[0].Teacher != "mgr Kurzela Anna, mgr Zeneli Andi" {
		t.Fatalf("n = %d, teacher = %q", n, events[0].Teacher)
	}
}

func TestNeedsReparseForParserThreeShortTeachers(t *testing.T) {
	if !NeedsReparse(model.Plan{Parser: 3, Events: []model.Event{{Teacher: "Bwp"}}}) {
		t.Fatal("plan z parsera 3 ze skrótem nie trafił do ponownego odczytu")
	}
	if NeedsReparse(model.Plan{Parser: ParserVersion, Events: []model.Event{{Teacher: "Bwp"}}}) {
		t.Fatal("plan z aktualnego parsera trafił do ponownego odczytu")
	}
}

func TestAbbreviationResolvedWithinSubject(t *testing.T) {
	ix := newTeacherIndex(nil)
	ix.names = []string{"dr hab. Stochaj Justyna", "dr Sowa Jan", "mgr Jarek Sławomir", "dr Nowak Piotr", "mgr Kowal Anna"}
	ix.people = subjectPeople{}
	ix.people.add("OLiOC", "w", "dr hab. Stochaj Justyna")
	ix.people.add("OLiOC", "ć", "dr hab. Stochaj Justyna")
	ix.people.add("LU", "w", "dr Nowak Piotr")
	ix.people.add("LU", "ć", "mgr Kowal Anna")

	if got, _ := ix.byAbbreviation("JS"); got != "" {
		t.Fatalf("JS bez przedmiotu → %q, chcę brak (kilka osób pasuje)", got)
	}
	for _, c := range []struct{ subject, typ, abbr, want string }{
		{"OLiOC", "w", "JS", "dr hab. Stochaj Justyna"},
		{"OLiOC", "ć", "Stj", "dr hab. Stochaj Justyna"},
		{"LU", "ć", "Kan", "mgr Kowal Anna"},
		{"LU", "w", "Npi", "dr Nowak Piotr"},
		{"LU", "w", "Xy", "Xy"},
		{"LU", "ć", "JS", "JS"},
		{"BRAK", "w", "Ku.A", "Ku.A"},
	} {
		if got := ix.byAbbreviations(c.subject, c.typ, c.abbr, nil); got != c.want {
			t.Errorf("%s(%s) %q → %q, chcę %q", c.subject, c.typ, c.abbr, got, c.want)
		}
	}
}

func TestUppercaseSurnameAbbreviation(t *testing.T) {
	ix := newTeacherIndex(nil)
	ix.names = []string{"dr Koczkodaj Maria", "mgr Kowal Marek", "dr Borowski Michał"}
	for abbr, want := range map[string]string{
		"M.KOCZ": "dr Koczkodaj Maria",
		"M.Boro": "dr Borowski Michał",
		"MR":     "",
	} {
		if got, _ := ix.byAbbreviation(abbr); got != want {
			t.Errorf("%q → %q, chcę %q", abbr, got, want)
		}
	}
}

func TestAbbreviationListedAsLegendRow(t *testing.T) {
	ix := newTeacherIndex(nil)
	legend := map[string]string{"D-SM": "mjr Dudek-Sowa Marek", "STANAG": "Egzamin STANAG"}
	if got := ix.byAbbreviations("PS", "w", "D-SM", legend); got != "mjr Dudek-Sowa Marek" {
		t.Errorf("D-SM → %q", got)
	}
	if got := ix.byAbbreviations("PS", "w", "STANAG", legend); got != "STANAG" {
		t.Errorf("STANAG → %q, chcę bez zmiany", got)
	}
}

func TestUnresolvedAbbreviationLoggedOnce(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	ix := newTeacherIndex(nil)
	ix.people = subjectPeople{}
	ix.people.add("PST", "w", "mgr Trzcińska Luiza")
	for i := 0; i < 3; i++ {
		ix.byAbbreviations("PST", "w", "Qz-X", nil)
	}
	if n := strings.Count(buf.String(), `"Qz-X"`); n != 1 {
		t.Fatalf("wpisów w logu: %d, chcę 1:\n%s", n, buf.String())
	}
	if !strings.Contains(buf.String(), "mgr Trzcińska Luiza") {
		t.Fatalf("log bez osób z legendy: %s", buf.String())
	}
}

func TestLegendAbbreviationRowsUnderSubject(t *testing.T) {
	legendCol := 10
	rows := [][2]string{
		{"Mat1", "Matematyka 1"},
		{"w 30", "dr Łydka Adrian"},
		{"B-G", "Barbara Gabriewicz"},
		{"M-R", "Marcin Robert"},
		{"Lu", "Logistyka usług"},
		{"w 10", "dr Nyszk Łukasz"},
	}
	var grid [][]Cell
	for i, r := range rows {
		grid = append(grid, []Cell{{Row: i, Col: legendCol, Text: r[0]}, {Row: i, Col: legendCol + 1, Text: r[1]}})
	}
	evidence := map[string]*abbrEvidence{
		normKey("B-G"): {other: 4},
		normKey("M-R"): {other: 2},
	}
	subjects, teachers, _, _, people := buildLegend(grid, legendCol, evidence)
	if teachers["B-G"] != "Barbara Gabriewicz" || teachers["M-R"] != "Marcin Robert" {
		t.Fatalf("prowadzący z legendy: %v", teachers)
	}
	if _, ok := subjects["B-G"]; ok {
		t.Fatal("skrót prowadzącego uznany za przedmiot")
	}
	if got := people["Mat1"][""]; len(got) != 3 {
		t.Fatalf("osoby przy Mat1: %v, chcę 3", got)
	}
	if got := people["Lu"][""]; len(got) != 1 || got[0] != "dr Nyszk Łukasz" {
		t.Fatalf("osoby przy Lu: %v", got)
	}
	ix := newTeacherIndex(teachers)
	if name, ok := ix.match("M-R"); !ok || name != "Marcin Robert" {
		t.Fatalf("M-R → %q", name)
	}
}

func TestAbbreviationIgnoresPolishDiacritics(t *testing.T) {
	ix := newTeacherIndex(nil)
	ix.names = []string{"dr Dąbrowska-Świder Małgorzata", "mgr Trzcińska Luiza", "dr Łydka Adrian", "mgr Żentara Tomasz"}
	for abbr, want := range map[string]string{
		"D-SM": "dr Dąbrowska-Świder Małgorzata",
		"Dsm":  "dr Dąbrowska-Świder Małgorzata",
		"LyA":  "dr Łydka Adrian",
		"ZT":   "mgr Żentara Tomasz",
		"ŁyA":  "dr Łydka Adrian",
	} {
		if got, _ := ix.byAbbreviation(abbr); got != want {
			t.Errorf("%q → %q, chcę %q", abbr, got, want)
		}
	}
}
