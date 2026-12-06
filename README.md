# WATplan

**[watplan.me](https://watplan.me)**

Darmowy plan zajęć dla wszystkich wydziałów Wojskowej Akademii Technicznej (WAT). Wpisz kod grupy, np. `WCY26IY1S1`, i od razu widzisz swój plan: czytelnie, na telefonie, bez logowania i bez reklam. WATplan obejmuje 830 grup z wydziałów WCY, WEL, WIG, WIM, WLO, WML, WTC i IOE.

A free, open-source class timetable for students of the Military University of Technology (WAT) in Warsaw. It turns the official schedule pages into a clean, phone-friendly timetable for 830 groups across all faculties.

<p align="center">
  <img src="docs/img/day-light.png" width="280" alt="Widok dnia w jasnym motywie: czwartkowe zajęcia grupy WMT26AX1S1 z paskiem postępu trwających ćwiczeń">
  <img src="docs/img/week-dark.png" width="280" alt="Widok tygodnia w ciemnym motywie: siatka zajęć od poniedziałku do piątku z kolorami przedmiotów">
</p>

## Funkcje

- Widok dnia, tygodnia i miesiąca; przewijanie strzałkami, klawiaturą albo gestem
- Przy każdych zajęciach rodzaj, sala i prowadzący; kolor dla każdego przedmiotu
- Pasek postępu bieżących zajęć i numer zajęć w cyklu (np. 6/15)
- Wyszukiwarka wszystkich grup, ulubione i strona `/plan/<ID>` dla każdej grupy
- Mapa kampusu: kliknięcie w salę pokazuje budynek i drogę do niego
- Eksport do kalendarza (`.ics`) i powiadomienia push o zmianach w planie
- Działa offline z ostatnio zapisaną wersją planu; jasny i ciemny motyw
- Bez logowania, bez reklam, open source

## Jak to działa

Serwer w Go pobiera plany grup ze stron WAT, zamienia je na dane i serwuje lekką aplikację webową. Plany są zapisywane, więc otwarcie planu nie wymaga kontaktu z WAT. Serwer sprawdza zmiany oszczędnie w tle: częściej, gdy plan niedawno się zmieniał, rzadziej, gdy od dawna stoi w miejscu. Gdy WAT jest niedostępny, użytkownicy widzą ostatnią zapisaną wersję.

## Uruchomienie lokalnie

Wymagany Go (wersja z `go.mod`).

```bash
git clone https://github.com/billypuding/watplan.git
cd watplan
go run ./cmd/watplan
```

Potem otwórz `http://127.0.0.1:8080`.

Żeby w ogóle nie łączyć się z WAT i serwować tylko zapisane plany z `data/`:

```bash
go run ./cmd/watplan -offline
```

## Dokumentacja

- [docs/architecture.md](docs/architecture.md): parser, cache, strony grup i SEO, mapa, frontend, nagłówki
- [docs/self-hosting.md](docs/self-hosting.md): wdrożenie, baza, CDN, push i wszystkie zmienne `PLANWAT_*`
- [docs/operations.md](docs/operations.md): alerty, limity, `/healthz`, `/api/status`, kopie zapasowe
- [docs/testing.md](docs/testing.md): testy jednostkowe, e2e i CI

## Zastrzeżenie

WATplan to niezależny projekt studencki, niezwiązany z Wojskową Akademią Techniczną. Źródłem prawdy jest zawsze oficjalny plan zajęć WAT.

WATplan is an independent student project, not affiliated with the Military University of Technology. The official schedule is always the source of truth.

## Licencja

MIT
