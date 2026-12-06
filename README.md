# WATplan

**[watplan.me](https://watplan.me)**

Darmowy plan zajęć dla wszystkich wydziałów Wojskowej Akademii Technicznej (WAT). Bez logowania, bez reklam. Wpisz kod grupy, np. `WCY26IY1S1`, i od razu widzisz swój plan.

A free, open-source class timetable for students of the Military University of Technology (WAT) in Warsaw. It turns the official schedule pages into a clean, phone-friendly timetable for 830 groups across WCY, WEL, WIG, WIM, WLO, WML, WTC and IOE.

<p align="center">
  <img src="docs/img/day-light.png" width="280" alt="Day view in the light theme: Thursday classes of group WMT26AX1S1 with a progress bar on the class in progress">
  <img src="docs/img/week-dark.png" width="280" alt="Week view in the dark theme: Monday to Friday grid of classes coloured by subject">
</p>

## Features

- Day, week and month views; move with arrows, the keyboard or a swipe
- Each class shows its type, room and teacher, with a colour for each subject
- A progress bar on the class in progress and the session number (e.g. 6/15)
- Search across all groups, favourites, and a page for every group at `/plan/<ID>`
- Campus map: tap a room to see its building and how to get there
- Calendar export (`.ics`) and push notifications about schedule changes
- Works offline with the last saved plan; light and dark theme
- No login, no ads, free and open source

## How it works

A Go server fetches group schedules from WAT's pages, turns them into data and serves a lightweight web app. Plans are stored, so opening one never has to wait for WAT. The server checks for changes sparingly in the background: more often when a plan changed recently, less often when it has been stable for a while. When WAT is unavailable, users see the last saved version.

## Running locally

Requires Go (the version in `go.mod`).

```bash
git clone https://github.com/billypuding/watplan.git
cd watplan
go run ./cmd/watplan
```

Then open `http://127.0.0.1:8080`.

To serve only the plans saved in `data/`, without contacting WAT at all:

```bash
go run ./cmd/watplan -offline
```

## Documentation

- [docs/architecture.md](docs/architecture.md): parser, caching, group pages and SEO, map, frontend, headers
- [docs/self-hosting.md](docs/self-hosting.md): deployment, database, CDN, push and every `PLANWAT_*` variable
- [docs/operations.md](docs/operations.md): alerts, limits, `/healthz`, `/api/status`, backups
- [docs/testing.md](docs/testing.md): unit tests, e2e tests, screenshots and CI

## Disclaimer

WATplan is an independent student project, not affiliated with the Military University of Technology. The official schedule is always the source of truth.

## License

MIT
