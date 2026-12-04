# Archreg

> Working title — the name is still open

A web tool for architecture students to check whether a building design fits the **detaljplan** for its site and the **Swedish building regulations** (Boverket's byggregler). Drop a pin on the map, import a model from Revit, Rhino or SketchUp, and get a list of what passes, what fails, and what has to be checked by hand — with each problem linked to the exact part of the model and the regulation it comes from.

The whole app is a **static web page**: no login, no backend, and the model never leaves the student's computer. Heavy work (reading models, running the rule checks) happens in the browser with **WebAssembly**.

Built as a project in a human–computer interaction course.

---

## The interface

The app is one screen. The header holds the three sections (**Site**, **Model**, **Regulation checks**, with a badge counting failures), *Upload model* and the SV | EN switch. Below it are the section's panel and the map.

### Site

![Start screen: curated test sites on the left, map of Östermalm with the sample plan outlined](docs/images/ui-1-start.png)

Click the map, use *Search site* (address, place, WGS84 or SWEREF 99 TM coordinates), or start with one of the curated Stockholm test sites.

![Valhallavägen 201 selected: plan summary and regulation groups on the left, plan zones on the map](docs/images/ui-2-site.png)

The panel shows the address, plan ID, the year it gained legal force, a link to the plan document and a short summary. The regulations are grouped by topic (*Land use*, *Where you can build*, *Height and size*, *Design and materials*). Groups that apply where your building stands open automatically and are marked *n at your building*. Each regulation expands to a plain-language reading, the original Swedish text and a **More** button. The map draws the plan area, prickmark (red), korsmark (orange) and the named height zones, and the chips below the panel ask the Regulation Guide to summarise or explain them.

### Model

![Model section: estimated height and footprint, model inventory, building outline placed on the plan](docs/images/ui-3-model.png)

*Upload model* (enabled once a site is picked) takes an `.ifc` or `.3dm` file or the sample building. Once a model is loaded, the button becomes *Upload revision* and *Remove upload* appears next to it. The panel shows the file name and format, estimated height and footprint, and a **model inventory**: building facts (use, apartments, bike/car spaces, EV chargers, lifts, ground level, property area), then storeys, rooms, windows, doors, layers and other components, each with its measurements and where the value came from. Values can be corrected in place, and the original stays visible next to the correction. *Import notes* list anything the reader had to guess.

On the map the outline sits at the pin. Drag it to move it, drag the round handle to rotate it, and use the reset button in the bottom-left corner to put it back on the pin. *3D model* shows the model on its own.

### Regulation checks

![Regulation checks: counters, 3D map with the sample building between preserved neighbours, list of failing checks](docs/images/ui-4-checks.png)

Counters at the top (*Needs revision*, *Missing information*, *Needs manual review*, *Passed*) jump to their section. The map switches to **3D map**: surrounding buildings, the sample sites' preserved neighbours, the plan's height limits as see-through blue volumes, and your model. Each check is one row with a short title, its source (*BFS 2024:12*, *Site & 3D*) and the figure that matters (“1.1 m · needs ≥ 1.5 m”). Selecting it highlights the affected parts in 3D and opens the explanation, the affected elements, **Review inputs** (fix a wrong room type, mark an escape window, enter a clear width) and the regulation text with a link to its source. Every change re-runs the checks.

### Regulation Guide

![Regulation Guide open beside the checks, showing a verified guide for neighbour clearance with fix options and follow-up questions](docs/images/ui-5-guide.png)

Opens on the right from any **More** button or from the suggestion chips (*Summarize site limits*, *Explain site zones*, *Prioritize fixes*, *Explain 3D conflicts*). Answers give the reasoning, design options to fix the problem, the quoted rule and a source link, followed by suggested follow-up questions. You can also type your own question. See [Questions](#questions-regulation-guide).

### History

Each check is saved as a revision in the browser (IndexedDB), with its findings, site, placement and inputs; the results panel shows which one you're on (*Latest · #1*). Once there's more than one, *History* appears in the header. *Report history* reopens an earlier report and its 3D model read-only. *Compare revisions* shows which checks were resolved, are new or changed, and flags when the site, plan, placement, inputs or ruleset differ between the two, so you know the change isn't only from the design.

<details>
<summary>Original design mockups (HCI course, before the prototype was built)</summary>

![Start screen with map and empty details panel](docs/images/01-start.png)
![Map with a pin on Valhallavägen 201 and site info in the panel](docs/images/02-pin-dropped.png)
![List of regulation problems next to a preview of the failing window](docs/images/03-regulation-problems.png)

</details>

---

## What it should do

### Site and detaljplan
- Search for an address or property, or drop a pin on the map.
- Find the detaljplan that applies at that point and show its regulations in plain language.
- Draw plan areas on the map: building zones, **prickmark** (land that may not be built on), **korsmark**, height limits, and so on.
- Older plans that only exist as scanned PDFs are shown as a link to the PDF, with a clear note that they **can't be checked automatically**.

### Model import

| Program | How to get the model into the app | Read in the browser with |
|---|---|---|
| **Revit** | Export as **IFC** (File → Export → IFC) | [`web-ifc`](https://github.com/ThatOpen/engine_web-ifc) (WASM) |
| **Rhino** | Upload the **.3dm** file directly, or export as IFC | [`rhino3dm.js`](https://github.com/mcneel/rhino3dm) (WASM) |
| **SketchUp** | Export as **IFC** (SketchUp Pro). There's no browser reader for `.skp` files | `web-ifc` (WASM) |

- IFC is the main format because it carries meaning: walls, windows, rooms and storeys, not just shapes. Room-based checks (bathroom size, ceiling height) need that.
- `.3dm` files carry geometry and layers but not much meaning. The app asks the user to map layers to building parts (for example *"Layer `Fönster` = windows"*) or limits itself to volume checks (height, footprint, position).
- **Placement:** student models are rarely georeferenced. After import, the user moves and rotates the building into place on the map. IFC files that already have coordinates in SWEREF 99 TM are placed automatically.

### Checks
Two groups of checks, shown separately:

**Detaljplan** — checked against the model's volume and position:
- Height (nockhöjd, byggnadshöjd, totalhöjd)
- Building area (byggnadsarea, BYA) and floor area (BTA), as m² or % of the property
- Number of storeys
- Building on prickmark or outside allowed zones
- Distance to the property boundary

**Building regulations** — checked against rooms and elements in the model:
- Room sizes (for example bathroom area)
- Ceiling heights
- Window sizes and daylight-related minimums
- Accessibility basics (door widths, entrance level)

Every check ends in one of four states:

| State | Meaning |
|---|---|
| Pass | The model meets the rule |
| Fail | The model breaks the rule — shows by how much, and where |
| Check manually | The rule needs human judgement (for example *"anpassas till omgivningen"*) |
| Missing data | The model lacks what's needed (for example no rooms in the IFC) |

The app must **never show a pass it can't back up**. When it's unsure, it says so.

### Questions (Regulation Guide)
The guide answers things like *"Why does my window fail?"* or *"What does e1 mean in this plan?"*. Answers are tried in this order:

1. **Verified guides** (`engine/app/guidance.go`): hand-written answers for the **More** buttons, the suggestion chips and common follow-ups (e.g. *"Does every bathroom need the 1.30 m turning circle?"*), built from the active plan and check results and cited to the BFS paragraph. They're marked *Verified guide* with a source link.
2. **Gemini**, when `GEMINI_API_KEY` is set on the server (`cmd/serve`): free questions go through `POST /api/ask`, which calls Gemini (`gemini-3.5-flash-lite` by default, configurable via `GEMINI_MODEL`, Interactions API with `store: false`) grounded in the active site, detaljplan, model summary and rule results. Marked *Grounded in active plan & BFS rules · verify official text*.
3. **Rule-based fallback** (`engine/app/chat.go`) for static hosting or offline: explains plan codes, failing checks and regulation basics straight from the app's data.

---

## Run it

Needs only [Go](https://go.dev/dl/) 1.27+. No Node, npm or TypeScript.

```sh
go run ./cmd/serve                 # builds web/wasm/app.wasm, serves http://localhost:8080
go test ./...                      # engine, geometry, ingest and app tests
```

Pick one of the curated test sites in the Site panel (or click the map), then **Upload model → Try sample** (or import an IFC / .3dm). The repo ships **three fictional sample plans** built on real Stockholm block geometry, with the surrounding buildings modelled in 3D, so it works before you have API access:

| Site | Plan | What it exercises |
|---|---|---|
| Valhallavägen Infill Block, Östermalm | `DP-VALHALLA-2023` | Perimeter block with preserved 5–6 storey neighbours, boulevard setback, courtyard korsmark, stepped 16 m / 8.5 m height zones |
| Hammarby Sjöstad Waterfront, Lugnets Allé | `DP-HAMMARBY-2021` | Mixed use (B/C), waterfront promenade, 26–49 m neighbours, courtyard korsmark |
| Ulvsunda Garden Block, Bromma | `DP-ULVSUNDA-1999` | Low-rise detached plot: 6.5 m height cap, 180 m² footprint limit, 4.5 m boundary setback |

Regenerate them with `go run ./cmd/fetch-plans -sample`.

Placing the building on the plan:

- The model's outline appears at the pin. **Drag it** to move it and **drag the round handle** next to it to rotate it; every move re-runs the checks.
- Search for or click another site (more than 150 m away) and the building moves there, keeping its rotation. **Reset to pin** (the button in the bottom-left corner of the map) puts it back on the pin, unrotated.
- The outline is **green** when it stands clear (inside the plan, off prickmark and korsmark), **red** when it stands on prickmark or breaks a placement rule, and **orange** when that can't be decided.
- **3D map** tilts the map and shows existing buildings with OpenStreetMap heights, the sample sites' preserved neighbours, your model in its real position, and the selected plan's height limits as see-through blue volumes (the plan area minus prickmark/korsmark, raised to the limit). A design that's too tall pokes through. OSM buildings under your model are flattened, since the design replaces them. Heights given "över nollplanet" need the ground level (RH 2000) in the Model inventory.
- **Language:** Swedish or English (the SV | EN switch in the header; defaults to the browser's language). The app's own text is translated in Go (`engine/i18n`, a Swedish catalogue keyed by the English text; a test checks every string has a translation); building rules carry their Swedish titles in `"sv"` in the rule JSON. Regulation quotes are always the original Swedish. Saved reports keep the language they were made in.
- **Storage:** the current design, its inputs and every saved revision stay in the browser (IndexedDB). Nothing is uploaded; clearing site data clears the history.

**Real detaljplaner, all of Sweden:** put your Lantmäteriet credentials in `.env` and run the server as usual.

**Which Lantmäteriet API you need:** only **Geodatakatalog Sökning v1**. In Lantmäteriet's API portal (see [for developers](https://lantmateriet.se/en/national-geodata-platform/for-developers)), create an application, subscribe it to that one API and use its **production** consumer key and secret (the sandbox keys don't work for it). The app reads the information type `detaljplan`, version `2`, from it.

| API | Needed? | What for |
|---|---|---|
| Geodatakatalog Sökning v1 | **Yes** | Plan boundaries and every planbestämmelse (text, category, area) |
| Geodatakatalog Nedladdning | No | Only the plan documents (PDF map and description). Without it the *Plan ↗* link answers 403 |
| Anything else (Fastighet, Byggnad, …) | No | — |

Lantmäteriet grants access per API, not per information type, so a Sökning subscription can technically also search other open types in the catalogue (e.g. `byggnad`). There is no detaljplan-only subscription. The app only ever asks for `detaljplan`, and the keys stay on the server.

```sh
# .env
LM_CLIENT_ID=...        # consumer key, Lantmäteriet API portal
LM_CLIENT_SECRET=...    # consumer secret
LM_ENV=prod             # or "ver" for Lantmäteriet's test environment

go run ./cmd/serve      # "plans: live from Lantmäteriet, cached in cache/plans"
```

With credentials, `serve` answers the app's requests for plan cells (`data/plans/<cx>_<cy>.json`, 1 km SWEREF squares) itself: the first time a cell is needed, when you search for or click a place, it queries the API for that square (padded by 200 m), keeps the plans that have gained legal force (*laga kraft*), and caches the result in `cache/plans` for a week (`-max-age`). Later visits are instant, and if the API is down a stale copy is used. The keys stay on the server. Map outlines load at most 12 cells at a time in this mode, so panning far out doesn't fire off hundreds of API calls. `-live=false` turns it off.

Coverage depends on the municipality: NGP holds the digital plans each municipality has delivered (mostly plans adopted since 2022, plus whatever older plans they've converted). Elsewhere the app says there's no digital detaljplan. Some municipalities (e.g. Malmö) leave the numbers out of the regulation text, so a height limit shows up without its value; those are on the plan map.

For a static host without a server, fetch an area into `web/data/plans` instead:

```sh
go run ./cmd/fetch-plans                                   # Stockholm inner city
go run ./cmd/fetch-plans -bbox 667000,6575000,680000,6588000 -dump raw.json
go run ./cmd/fetch-plans -sample                           # back to the sample data
```

### Docker / Raspberry Pi

A GitHub Action (`.github/workflows/docker.yml`) tests the code and pushes a multi-arch image (amd64, arm64, arm/v7) to Docker Hub on every push to `master` and on `v*` tags. Repository secrets (*Settings → Secrets and variables → Actions → New repository secret*, or `gh secret set NAME`):

| Secret | Required | Used for |
|---|---|---|
| `DOCKERHUB_USERNAME` | yes | Docker Hub user, also the image name prefix |
| `DOCKERHUB_TOKEN` | yes | Docker Hub access token |
| `LM_CLIENT_ID` | no | Lantmäteriet consumer key (Geodatakatalog Sökning) |
| `LM_CLIENT_SECRET` | no | Lantmäteriet consumer secret |

With the `LM_` secrets set, the build tries to fetch Stockholm's real plans and bake them into the image. Lantmäteriet blocks requests from outside Sweden (*HTTP 403: Geolocation Block*), which usually includes GitHub's runners, so the image then keeps the sample plans and the build carries on. Live mode on a server in Sweden is unaffected. The keys themselves never go into the image (it's public on Docker Hub). For all of Sweden, give them to the running container with `--env-file`:

```sh
docker run -d --restart unless-stopped -p 8080:8080 --name archreg <dockerhub-user>/archreg

# Real plans for all of Sweden, fetched on demand; the volume keeps the cache:
docker run -d --restart unless-stopped -p 8080:8080 --env-file .env \
  -v archreg-cache:/app/cache --name archreg <dockerhub-user>/archreg
```

---

## Architecture

Everything that has logic is **Go**. The browser runs one WASM module (`cmd/wasm`) that holds the whole app: rules engine, plan lookup, SWEREF 99 TM conversion, turning raw geometry into rooms/windows/doors, the chat answers, and even the side panel's HTML (`html/template`). `web/app.js` is thin glue: the map, the 3D view and the IFC/Rhino readers are JavaScript libraries, so something has to call them; it forwards events to Go and applies the view Go returns.

```mermaid
flowchart LR
    subgraph Build["Build time (cmd/fetch-plans, holds API keys)"]
        NGP[Lantmäteriet NGP<br/>detaljplan API] --> Conv[Normalise + split<br/>into 1 km grid]
    end

    subgraph Static["Static files (web/)"]
        Conv --> Cells[data/plans/*.json]
        RJSON[rules/*.json<br/>embedded in WASM]
        WASM[wasm/app.wasm]
    end

    subgraph Browser["Browser (all client-side)"]
        Glue[app.js glue] --> Map[MapLibre GL]
        Glue --> Viewer[three.js]
        Glue --> Loader[web-ifc / rhino3dm<br/>→ raw triangles]
        Loader --> Go
        Glue <--> Go[Go WASM app<br/>ingest · plans · rules · panel · chat]
        Cells --> Go
    end
```

### Stack

| Part | Choice | Why |
|---|---|---|
| App logic + UI rendering | **Go → WASM** (`GOOS=js GOARCH=wasm`), `html/template` | One language for engine, pipeline, server and UI |
| Glue | One plain ES module (`web/app.js`), no build step | The map/3D/IFC libraries are JavaScript |
| Map | [MapLibre GL JS](https://maplibre.org/) + [OpenFreeMap](https://openfreemap.org/) grey style | Open source, no key |
| 3D view | [three.js](https://threejs.org/), on its own and drawn into the map as a MapLibre custom layer | Standard for 3D in the browser |
| IFC reading | `web-ifc` (C++ → WASM) | Fast IFC parsing in the browser |
| Rhino reading | `rhino3dm.js` (C++ → WASM) | McNeel's official `.3dm` library |
| Plan data | Static JSON in a 1 km SWEREF grid | The browser loads only the cells it needs; no database |
| Data pipeline, dev server | Go (`cmd/fetch-plans`, `cmd/serve`) | Same types as the engine |
| Hosting | Any static host, or the Docker image | |

JS libraries load from jsDelivr with pinned versions (see the import map in `web/index.html`).

### Rules engine
The engine (`engine/rules`) is a pure function, also usable from the command line (`go run ./cmd/archreg-check -rules rules/boverket-2026.json input.json`) and from JS as `archreg.check(inputJSON)`:

```
Check(model, plan, rules) → results
```

**Input:**
```json
{
  "model": {
    "footprint": [[674210.2, 6581340.1], "..."],
    "footprintMethod": "convexHull",
    "ridgeHeight": 6.9,
    "storeys": 2,
    "building": { "use": "apartments", "apartments": 12, "bikeParking": 20 },
    "rooms": [{ "id": "R12", "type": "bathroom", "area": 3.6, "ceilingHeight": 2.35, "minDimension": 1.2 }],
    "windows": [{ "id": "W-04", "name": "Fönster sovrum", "width": 0.9, "height": 1.1, "sillHeight": 0.9, "escape": true }],
    "doors": [{ "id": "D1", "width": 0.9, "height": 2.1, "isExternal": true }]
  },
  "plan": { "id": "0180K-P2023/04", "regulations": ["..."] },
  "ruleset": "boverket-2026"
}
```

**Output:**
```json
{
  "results": [
    {
      "ruleId": "dp.prickmark",
      "group": "detaljplan",
      "status": "fail",
      "message": "4.0 m² of the building is on prickmark (land that may not be built on).",
      "elements": ["footprint"],
      "source": { "title": "Detaljplan 0180K-P2023/04" }
    },
    {
      "ruleId": "bfs2024-7.escapeWindow",
      "group": "regulations",
      "status": "fail",
      "message": "Window Fönster sovrum: width plus height is 1.1 m, so the opening width plus height is certainly below 1.5 m.",
      "elements": ["W-04"],
      "text": "Fönster eller motsvarande för utrymning ska […]",
      "source": { "title": "BFS 2024:7 Säkerhet i händelse av brand", "section": "2 kap. 26 §", "url": "…" }
    }
  ],
  "summary": { "fail": 2, "manual": 9, "missing": 1, "pass": 6 }
}
```

How the engine stays honest:
- The footprint is a convex hull, so it can only **overestimate**. A fail that depends on it (prickmark, BYA) becomes *check manually*.
- An overall door or window size below the limit is a **real fail**, since the clear opening is always smaller. An overall size above the limit only gives *check manually*.
- Rules marked `necessary` (e.g. a 1.30 m turning circle needs the bathroom's shortest side to be at least 1.30 m) can fail, but never pass on their own.
- Rules with `binding: false` (e.g. the old 2.40 m room height) only give guidance.
- Rules with `verified: false` never produce a pass.

---

## Data

### Map
- **Lantmäteriet's Topografisk webbkarta, *nedtonad* (grey)** matches the design. It's available as WMTS in SWEREF 99 TM and Web Mercator, but it requires a Lantmäteriet (Geotorget) account and credentials, even for the open-data overview version.
- Because credentials can't be hidden in a static site, the options are:
  1. **Default for development:** OpenStreetMap-based vector tiles (for example [OpenFreeMap](https://openfreemap.org/)), styled grey to match the design. No key needed.
  2. **Lantmäteriet map in production:** a tiny proxy (for example a Cloudflare Worker) that adds the credentials and only accepts requests from the app's domain.
- Map data © Lantmäteriet / © OpenStreetMap contributors, shown as attribution on the map.

### Detaljplaner
- Since 1 January 2022, new detaljplaner must be digital, and municipalities publish them through Lantmäteriet's **Nationella geodataplattformen (NGP)**.
- With credentials, the server fetches the plans for any place in Sweden on demand and caches them. Without, a build script fetches a chosen area (by default **Stockholm**), converts it, and publishes static files.
- Plan regulations are classified from their catalogue wording (Boverket's **planbestämmelsekatalog**), e.g. *"Marken får inte förses med byggnad"* → prickmark, *"Högsta nockhöjd är … meter"* → ridge height. Regulations the municipality wrote as free text become *check manually*.
- `cmd/fetch-plans` uses the **Geodatakatalog Sökning, detaljplan v2** API (OGC API Features / STAC search, OAuth2 client credentials). Plans and their planbestämmelser are separate features, linked by a `huvudobjekt` link. The client lives in `engine/ngp`, shared with `cmd/serve`'s on-demand mode; it renews the token when it expires or is revoked (Lantmäteriet revokes the old token whenever the same keys ask for a new one).
- Plans adopted before the digital requirement are mostly scanned PDFs → shown, not checked.
- Definitions such as *byggnadshöjd* depend on when the plan was adopted. The engine has to use the definition that was in force at that time.

### Building regulations
`rules/boverket-2026.json` encodes the rules **in force in November 2026**, each with its exact chapter/paragraph and the quoted regulation text, taken from the official PDFs at rinfo.boverket.se:

| Regulation | In force | What the app checks |
|---|---|---|
| BFS 2024:7 Brandskydd (amended by BFS 2025:10) | 1 Jul 2025 | Escape window sizes and sill height (2 kap. 26 §) |
| BFS 2024:8 Hygien, hälsa och miljö | 1 Jul 2025 | Room height (functional; old 2.40 m as reference), daylight factor and view out, ventilation (manual) |
| BFS 2024:9 Säkerhet vid användning | 1 Jul 2025 | Free height in doors 2.00 m, child safety for low windows |
| BFS 2024:11 Bostäders lämplighet | 1 Jul 2025 | Room for personal hygiene |
| BFS 2024:12 Tillgänglighet | 1 Jul 2025 | Door clear width 0.80 / 0.76 m, 1.30 m turning circle in a bathroom, lifts, entrance level |
| **BFS 2026:4 Hållbar mobilitet** | **1 Jul 2026** | Two bike parking spaces per apartment, EV charging points |
| **BFS 2026:9 Energihushållning** | **1 Oct 2026** | Replaces BBR chapter 9. Needs an energy calculation, so manual |

- The transition period for BFS 2024:6–13 ended on 30 June 2026. BBR may still be used for energy requirements on bygglov applications submitted before 1 October 2027.
- Most of the new rules are **functional** (e.g. room height must be "sufficient"), so many results are *check manually* by design.
- A rule looks like this:

```json
{
  "id": "bfs2024-12.door.entrance",
  "title": "Entrance door clear width",
  "appliesTo": "door",
  "where": { "isExternal": [true] },
  "when": [{ "property": "use", "op": "in", "value": ["apartments", "nonResidential"] }],
  "check": { "property": "clearWidth", "op": ">=", "value": 0.80, "unit": "m", "upper": "width" },
  "text": "öppningsmåttet för fri passage minst 0,80 meter.",
  "source": { "title": "BFS 2024:12", "section": "1 kap. 6 §, 2 kap. 1 §", "url": "…" },
  "verified": true
}
```

`go run ./cmd/archreg-check -validate rules/*.json` checks rule files, and the tests run every rule against a sample model.

---

## API keys and why there is no runtime backend

Any key used by code running in the browser can be read by the user: it shows up in the request in DevTools → Network. Hiding it in obfuscated JavaScript or compiled WASM doesn't change that. So:

- **No secret keys in the app.** Ever.
- Keys live only in the **build script** (as GitHub Actions secrets) or on the **server** (`cmd/serve`, via environment variables, a `chmod 600 .env` file excluded by `.gitignore` and `.dockerignore`, or Docker/systemd `*_FILE` secrets such as `GEMINI_API_KEY_FILE`, `LM_CLIENT_ID_FILE`, `LM_CLIENT_SECRET_FILE`).
- `cmd/serve` holds `LM_CLIENT_ID`/`LM_CLIENT_SECRET` for live detaljplaner and `GEMINI_API_KEY` for `POST /api/ask`; the browser only ever sees plan JSON and chat replies. Without credentials the site still runs fully statically with sample plans and rule-based chat.
- Address search uses [Photon](https://photon.komoot.io) (OpenStreetMap, no key, built for search-as-you-type) for suggestions. Nominatim is the fallback for submitted searches and does the reverse lookup when you click the map; its usage policy forbids autocomplete, so it never gets keystrokes. The search box also takes coordinates: WGS84 (`59.3468, 18.0835`) or SWEREF 99 TM (`674800 6582000`).

---

## Project structure

```
.
├── cmd/
│   ├── wasm/             # The browser app: exposes globalThis.archreg
│   ├── serve/            # Server (builds the WASM first; fetches plans on demand); used in the Docker image
│   ├── fetch-plans/      # Data pipeline: NGP detaljplaner → web/data/plans (+ -sample)
│   └── archreg-check/    # CLI for the rules engine
├── engine/
│   ├── rules/            # Rules engine: detaljplan + building regulation checks
│   ├── ingest/           # Raw IFC/3dm geometry → rooms, windows, doors, heights, footprint
│   ├── geo/              # SWEREF 99 TM ⇄ WGS84, hulls, polygons
│   ├── plans/            # Plan data store (1 km grid), lookup by point
│   ├── ngp/              # Lantmäteriet NGP client (detaljplan search, token handling); server-side only
│   ├── i18n/             # Swedish catalogue for the app's own text
│   └── app/              # App state, actions, panel templates, inventory and inputs,
│                         #   revisions, verified guides, chat
├── rules/                # Hand-written rule definitions (JSON, embedded in the WASM)
├── web/                  # index.html, app.js (glue), revisions.js (IndexedDB history),
│                         #   style.css, data/, wasm/ (built)
├── Dockerfile            # Multi-arch image (amd64, arm64, arm/v7)
├── .github/workflows/    # Test + build + push to Docker Hub
└── docs/images/          # Original design mockups
```

---

## Known limitations

- Only plans that exist in digital form can be checked automatically.
- Without Lantmäteriet credentials, only the three sample sites (or an area fetched with `cmd/fetch-plans`) are covered. With them, coverage depends on which plans each municipality has delivered digitally.
- Revision history lives in one browser; it isn't synced between devices.
- Rule coverage is limited to requirements that can be measured from a model. Many regulations need professional judgement.
- Results depend on how well the model is built and exported (correct storeys, room types, units).
- **This is a learning tool, not an official review.** The building permit process (bygglov) at the municipality is what counts.

---

## Roadmap

Done:

- Map, pin drop and address search; live detaljplaner for all of Sweden via Lantmäteriet
- IFC and `.3dm` import, placement and rotation on the map, 2D/3D map and model views
- Rules engine (Go → WASM): detaljplan volume checks and BFS 2024–2026 building rules
- Model inventory with editable inputs, revision history and comparison
- Regulation Guide: verified guides, Gemini answers, rule-based fallback
- Swedish and English

Next:

- User tests with architecture students (HCI course)
- More rules that can be measured from a model; better room/element detection in `.3dm`
- Live sync from Rhino/Grasshopper (or Speckle)

---

## Sources

- [Lantmäteriet — Nationella geodataplattformen and digital detaljplaner](https://www.lantmateriet.se/)
- [Boverket — Planbestämmelsekatalogen (open data)](https://www.boverket.se/sv/PBL-kunskapsbanken/planering/detaljplan/planbestammelser/planbestammelsekatalogen/)
- [Boverket — Boverkets nya byggregler](https://www.boverket.se/sv/PBL-kunskapsbanken/regler-om-byggande/byggregelsystemet/nya-byggregler)
- [Boverket — Nu gäller Boverkets nya byggregler fullt ut](https://www.boverket.se/sv/om-boverket/nyheter-aktuellt/nyheter/nu-galler-boverkets-nya-byggregler/)
- [Lantmäteriet — Topographic web map, overview (open data)](https://www.lantmateriet.se/en/geodata/geodata-products/product-list/topographical-web-map-view-service-overview/)
