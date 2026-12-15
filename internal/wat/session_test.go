package wat

import (
	"os"
	"testing"

	"github.com/billypuding/watplan/internal/model"
)

func TestSessionTeachersFromLegend(t *testing.T) {
	f, err := os.Open("testdata/wel_WEL26DX2S1.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	events, err := ParsePlan(f, 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ typ, teacher string }{
		"2027-02-15 08:00": {"zaliczenie poprawkowe", "dr Ptaszek Stanisław"},
		"2027-02-15 09:50": {"zaliczenie poprawkowe", "dr Warchał Arnold"},
		"2027-02-15 11:40": {"zaliczenie poprawkowe", "dr inż. Majda-Zdancewicz Ewelina"},
		"2027-02-16 11:40": {"Egzamin", "dr Lubowiecki Paweł"},
		"2027-02-17 08:00": {"zaliczenie poprawkowe", "dr Szadkowska Eliza"},
		"2027-02-17 09:50": {"zaliczenie poprawkowe", "dr inż. Konatowski Stanisław"},
		"2027-02-18 08:00": {"zaliczenie poprawkowe", "dr inż. Ciechulski Tomasz"},
		"2027-02-18 09:50": {"zaliczenie poprawkowe", "dr hab. Domańska-Szaruga Beata"},
		"2027-02-19 08:00": {"Egzamin", "dr Lubowiecki Paweł"},
	}
	seen := 0
	for _, ev := range events {
		w, ok := want[ev.Date+" "+ev.Start]
		if !ok {
			continue
		}
		seen++
		if ev.Type != w.typ || ev.Teacher != w.teacher {
			t.Errorf("%s %s %s: typ %q, prowadzący %q, chcę %q, %q", ev.Date, ev.Start, ev.Subject, ev.Type, ev.Teacher, w.typ, w.teacher)
		}
	}
	if seen != len(want) {
		t.Errorf("znaleziono %d z %d zajęć w sesji", seen, len(want))
	}
}

func TestNeedsReparseForOneTeacherOnUntypedSubjects(t *testing.T) {
	events := []model.Event{
		{Subject: "Etyka zawodowa", Teacher: "dr inż. Ciechulski Tomasz"},
		{Subject: "Wybrane zagadnienia prawa", Teacher: "dr inż. Ciechulski Tomasz"},
		{Subject: "Wprowadzenie do studiowania", Teacher: "dr inż. Ciechulski Tomasz"},
	}
	if !NeedsReparse(model.Plan{Parser: 8, Events: events}) {
		t.Fatal("plan z jednym prowadzącym na trzech przedmiotach bez typu nie trafił do ponownego odczytu")
	}
	if NeedsReparse(model.Plan{Parser: ParserVersion, Events: events}) {
		t.Fatal("plan z aktualnego parsera trafił do ponownego odczytu")
	}
	events[2].Type = "wykład"
	if NeedsReparse(model.Plan{Parser: 8, Events: events}) {
		t.Fatal("dwa przedmioty bez typu nie powinny wymuszać ponownego odczytu")
	}
}
