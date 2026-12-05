package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billypuding/watplan/internal/config"
	"github.com/billypuding/watplan/internal/model"
	"github.com/billypuding/watplan/internal/store"
	"github.com/billypuding/watplan/internal/wat"
)

func wloFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../wat/testdata/plan_wlo.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func misparsedWLO() model.Plan {
	return model.Plan{
		FetchedAt:  "2026-11-20 10:00:00",
		ModifiedAt: "2026-11-01 08:00:00",
		ETag:       `"stary"`,
		Events: []model.Event{
			{Date: "2026-10-01", Start: "08:00", End: "09:35", Subject: "ZCzajko", Teacher: "WF(ć)", Room: "2PL/21KP ; WLO26FW4S0 ; WLO26FW5S0"},
			{Date: "2026-10-01", Start: "11:40", End: "13:15", Subject: "OleM", Teacher: "TW(w)", Room: "WLO26FW4S0, 111 58, T1W"},
		},
	}
}

func TestMisparsedDetection(t *testing.T) {
	if !wat.Misparsed(misparsedWLO().Events) {
		t.Fatal("zepsuty plan WLO nie został rozpoznany")
	}
	ok := []model.Event{{Room: "111 58"}, {Room: "aula/ 135"}, {Room: "128 K ; 127 K"}, {Room: "032 S"}, {Room: "AW 3/038"}}
	if wat.Misparsed(ok) {
		t.Fatal("poprawne sale uznane za zepsute")
	}
}

func TestNeedsReparseAfterAbbreviationFix(t *testing.T) {
	abbr := []model.Event{{Teacher: "ŻT", Room: "255 S"}}
	full := []model.Event{{Teacher: "mgr inż. Żentara Tomasz", Room: "255 S"}}
	cases := []struct {
		plan model.Plan
		want bool
	}{
		{model.Plan{Parser: 2, Events: abbr}, true},
		{model.Plan{Parser: 2, Events: full}, false},
		{model.Plan{Parser: wat.ParserVersion, Events: abbr}, false},
		{misparsedWLO(), true},
	}
	for i, c := range cases {
		if got := wat.NeedsReparse(c.plan); got != c.want {
			t.Errorf("%d: %v, chcę %v", i, got, c.want)
		}
	}
}

func TestReparseIsSilentAndFetchesFullPage(t *testing.T) {
	var body atomic.Value
	body.Store(wloFixture(t))
	u, st, cfg := newTestUpdater(t, &body)
	cfg.ID = "WLO26FW4S0"
	if err := st.Save(cfg.ID, misparsedWLO()); err != nil {
		t.Fatal(err)
	}
	var notified atomic.Int32
	u.OnChange(func(config.PlanConfig, model.Change) { notified.Add(1) })

	if err := u.Update(cfg); err != nil {
		t.Fatal(err)
	}
	plan := loadPlan(t, st, cfg.ID)
	if plan.Parser != wat.ParserVersion || wat.Misparsed(plan.Events) || len(plan.Events) < 250 {
		t.Fatalf("po naprawie: parser %d, zepsuty %v, zajęć %d", plan.Parser, wat.Misparsed(plan.Events), len(plan.Events))
	}
	if plan.ModifiedAt != "2026-11-01 08:00:00" {
		t.Fatalf("data zmiany przesunięta na %s, choć WAT nic nie zmienił", plan.ModifiedAt)
	}
	if h, _ := st.History(cfg.ID); len(h) != 0 {
		t.Fatalf("naprawa odczytu zapisała historię: %d wpisów", len(h))
	}
	time.Sleep(50 * time.Millisecond)
	if notified.Load() != 0 {
		t.Fatal("naprawa odczytu wysłała powiadomienie")
	}
}

func TestNormalChangeAfterRepairStillNotifies(t *testing.T) {
	var body atomic.Value
	body.Store(planHTML(10))
	u, st, cfg := newTestUpdater(t, &body)
	u.clock = func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) }
	if err := u.Update(cfg); err != nil {
		t.Fatal(err)
	}
	if p := loadPlan(t, st, cfg.ID); p.Parser != wat.ParserVersion {
		t.Fatalf("nowy plan bez wersji parsera: %d", p.Parser)
	}
	body.Store(planHTML(9))
	if err := u.Update(cfg); err != nil {
		t.Fatal(err)
	}
	if h, _ := st.History(cfg.ID); len(h) != 1 {
		t.Fatalf("zwykła zmiana bez historii: %d wpisów", len(h))
	}
}

func TestRepairMisparsedFixesOnlyBrokenPlans(t *testing.T) {
	var body atomic.Value
	body.Store(wloFixture(t))
	u, st, cfg := newTestUpdater(t, &body)
	broken := config.PlanConfig{ID: "WLO26FW4S0", URL: cfg.URL, StartYear: 2026}
	fine := config.PlanConfig{ID: "WML26AX1S1", URL: cfg.URL + "/inny", StartYear: 2026}
	st.Save(broken.ID, misparsedWLO())
	st.Save(fine.ID, model.Plan{FetchedAt: "2026-11-20 10:00:00", Events: []model.Event{{Date: "2026-10-01", Start: "08:00", Subject: "Mat", Room: "19 36"}}})
	reg := config.NewRegistry([]config.PlanConfig{broken, fine})
	if got := u.misparsedPlans(reg); len(got) != 1 || got[0].ID != broken.ID {
		t.Fatalf("do naprawy: %+v", got)
	}
	u.RepairMisparsed(context.Background(), reg, time.Millisecond, time.Millisecond)
	if p := loadPlan(t, st, broken.ID); wat.Misparsed(p.Events) {
		t.Fatal("plan nie został naprawiony")
	}
	if p := loadPlan(t, st, fine.ID); p.FetchedAt != "2026-11-20 10:00:00" {
		t.Fatal("poprawny plan został pobrany ponownie")
	}
	if len(u.misparsedPlans(reg)) != 0 {
		t.Fatal("po naprawie nadal są plany do naprawy")
	}
}

func TestRepairRetriesFailedPlansLater(t *testing.T) {
	var body atomic.Value
	body.Store("<html>chwilowo zła strona</html>")
	u, st, cfg := newTestUpdater(t, &body)
	broken := config.PlanConfig{ID: "WLO26FW4S0", URL: cfg.URL, StartYear: 2026}
	st.Save(broken.ID, misparsedWLO())
	reg := config.NewRegistry([]config.PlanConfig{broken})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		u.RepairMisparsed(ctx, reg, time.Millisecond, 20*time.Millisecond)
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	if !wat.Misparsed(loadPlan(t, st, broken.ID).Events) {
		t.Fatal("zepsuta strona nie powinna naprawić planu")
	}
	body.Store(wloFixture(t))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("naprawa nie ponowiła nieudanego planu")
	}
	if wat.Misparsed(loadPlan(t, st, broken.ID).Events) {
		t.Fatal("plan nadal zepsuty po ponowieniu")
	}
}

func TestGarbledPlanIsRepairedSilently(t *testing.T) {
	var body atomic.Value
	body.Store(planHTML(10))
	u, st, cfg := newTestUpdater(t, &body)
	broken := model.Plan{
		FetchedAt:  "2026-11-20 10:00:00",
		ModifiedAt: "2026-11-01 08:00:00",
		Parser:     wat.ParserVersion,
		ETag:       `"stary"`,
		Events:     []model.Event{{Date: "2026-01-05", Start: "08:00", End: "09:35", Subject: "Materia�oznawstwo"}},
	}
	if err := st.Save(cfg.ID, broken); err != nil {
		t.Fatal(err)
	}
	good := model.Change{At: "2026-11-10 10:00:00", Added: []model.Event{{Subject: "Fizyka"}}}
	bad := model.Change{At: "2026-11-30 21:36:21", Added: []model.Event{{Subject: "Materia�oznawstwo"}}}
	if err := st.AddHistory(cfg.ID, good, 40); err != nil {
		t.Fatal(err)
	}
	if err := st.AddHistory(cfg.ID, bad, 40); err != nil {
		t.Fatal(err)
	}
	if !wat.NeedsReparse(broken) {
		t.Fatal("plan z uszkodzonymi znakami nie trafił do naprawy")
	}
	var notified atomic.Int32
	u.OnChange(func(config.PlanConfig, model.Change) { notified.Add(1) })

	if err := u.Update(cfg); err != nil {
		t.Fatal(err)
	}
	plan := loadPlan(t, st, cfg.ID)
	if wat.Garbled(plan.Events) || len(plan.Events) != 10 {
		t.Fatalf("po naprawie: uszkodzony %v, zajęć %d", wat.Garbled(plan.Events), len(plan.Events))
	}
	h, _ := st.History(cfg.ID)
	if len(h) != 1 || h[0].At != good.At {
		t.Fatalf("historia po naprawie: %+v, chcę tylko wpis z %s", h, good.At)
	}
	time.Sleep(50 * time.Millisecond)
	if notified.Load() != 0 {
		t.Fatal("naprawa znaków wysłała powiadomienie")
	}
}

func TestGarbledFetchKeepsGoodPlan(t *testing.T) {
	var body atomic.Value
	body.Store(planHTML(10))
	u, st, cfg := newTestUpdater(t, &body)
	if err := u.Update(cfg); err != nil {
		t.Fatal(err)
	}
	body.Store(strings.ReplaceAll(planHTML(10), "Przedmiot", "Przedmi�t"))
	if err := u.Update(cfg); err == nil {
		t.Fatal("odczyt z uszkodzonymi znakami przyjęty bez błędu")
	}
	plan := loadPlan(t, st, cfg.ID)
	if wat.Garbled(plan.Events) {
		t.Fatal("uszkodzony odczyt nadpisał dobry plan")
	}
	if h, _ := st.History(cfg.ID); len(h) != 0 {
		t.Fatalf("uszkodzony odczyt zapisał historię: %d wpisów", len(h))
	}
}

func TestRepairStopsAtHalfOfDailyBudget(t *testing.T) {
	var apiHits atomic.Int64
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiHits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(wloFixture(t)))
	}))
	t.Cleanup(api.Close)
	t.Setenv("PLANWAT_PROXY", "")
	t.Setenv("PLANWAT_PROXY_HOST", "")
	t.Setenv("PLANWAT_SCRAPER_PROVIDER", "scrapingant")
	t.Setenv("PLANWAT_SCRAPER_KEY", "test-key")
	t.Setenv("PLANWAT_SCRAPER_API_URL", api.URL)
	t.Setenv("PLANWAT_FETCH_INTERVAL", "0")
	t.Setenv("PLANWAT_BUDGET_SCRAPER_DAILY", "4")
	st, err := store.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fetcher, err := wat.NewFetcher()
	if err != nil {
		t.Fatal(err)
	}
	u := NewUpdater(st, fetcher)
	var plans []config.PlanConfig
	for _, id := range []string{"WLO26FW4S0", "WLO26FW5S0", "WLO26FW6S0", "WLO26FW7S0"} {
		cfg := config.PlanConfig{ID: id, URL: "http://example.test/" + id, StartYear: 2026}
		plans = append(plans, cfg)
		if err := st.Save(id, misparsedWLO()); err != nil {
			t.Fatal(err)
		}
	}
	fixed, ok := u.repairRound(context.Background(), plans, time.Millisecond)
	if !ok || fixed != 2 || apiHits.Load() != 2 {
		t.Fatalf("naprawiono %d, zapytań %d, chcę 2 i 2 (połowa limitu 4)", fixed, apiHits.Load())
	}
}
