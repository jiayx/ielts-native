<p align="center">
  <img src="icon/icon.png" alt="Prep9 Icon" width="112" height="112" />
</p>

<h1 align="center">Prep9</h1>

<p align="center">
  A pure-Go native desktop IELTS on Computer (Inspera) practice &amp; review client built with <a href="https://github.com/egoist/mygo">MyGo</a>.<br/>
  Zero WebView · Zero Electron · Zero CGO · macOS &amp; Windows Native
</p>

<p align="center">
  <a href="https://github.com/jiayx/prep9/releases">Releases</a> ·
  <a href="./PACK_FORMAT.md">Pack Format</a>
</p>

---

**Prep9 is a clean exam engine shell only.** No exam questions, audio recordings, or copyrighted materials are bundled in this repository. All exam content is dynamically loaded from decoupled `.zip` packs via **Pack Store** (`catalog.json` subscriptions) or local `.zip` drag-and-drop / import.

## Screenshots

### Test Library
![Prep9 Test Library](docs/screenshots/library.png)

### Pack Store (Virtualized List &amp; Generic Facet Filters)
![Prep9 Pack Store](docs/screenshots/store.png)

### Inspera Exam Shell (Split-Pane, Highlights &amp; Drag-and-Drop)
![Prep9 Exam Shell](docs/screenshots/exam.png)

### Reading Review (Structured Explanations &amp; Bidirectional Q# Locate)
![Prep9 Reading Review](docs/screenshots/review.png)

---

## Features
- **Decoupled Pack Store & Local Library**:
  - Subscribe to multiple remote or local `catalog.json` sources via a clean modal manager with expandable error badges
  - Virtualized high-density list supporting 1,000+ packs at 120fps with instant search, generic data-driven facet filters (`Part`, `Frequency`, `Month`, etc.), install status filter, and multi-mode sorting
  - Live download progress, SHA-256 verification, download timestamps, and drag-and-drop local `.zip` / `.ielts` import
- **1:1 Official Inspera Exam Shell**:
  - White `56px` header (`IELTS` mark, Candidate ID + 10m/5m alert timer, Fullscreen, `≡ Options`, `Notes` drawer toggle)
  - Resizable 50/50 split pane for Reading & Writing; side-by-side Map + Questions for Listening
  - Official drag-and-drop List of Headings, Summary Word Bank (`drag-match`), and Matrix radio grid
  - Overlapping highlights (`#754e5a` simple, `#2b52c6` note, `#ed7df8` overlap) + right-side docked `Notes` drawer
  - 3 contrast themes (`Black on white`, `White on black`, `Yellow on black`) and 3 text sizes (`Regular`, `Large`, `Extra large`), with `Cmd+F` / `Ctrl+F` disabled during exam
- **Smart Review & Analytics**:
  - **Bidirectional Evidence Locate**: Click any `Q#` badge or highlighted evidence sentence in the passage to jump to its answer card, or click `定位原文 ↗` on any card to scroll to and highlight the exact evidence sentence in the passage
  - **Structured Explanation Cards**: Cleanly separated location badge, evidence quote block, translation, and highlighted analysis
  - **Native Streaming Audio & Word-Synced Transcript**: Pure-Go MP3 streaming (`mygo/audio`), pitch-preserving speed `0.85x–1.25x`, instant click-to-seek, and 60fps word-by-word karaoke highlighting when `timings.json` is present

## Download
Download the latest prebuilt binaries from [GitHub Releases](https://github.com/jiayx/prep9/releases):
- **macOS (Apple Silicon + Intel Universal)**: `prep9-*-macos-universal.dmg` — open `.dmg` and drag `Prep9.app` into `Applications`
- **Windows (Portable Single File)**: `prep9-*-windows-amd64-portable.exe` — double-click to run directly (data stored in `%APPDATA%\prep9`)
- **Windows (Installer)**: `prep9-*-windows-amd64-setup.exe` — standard NSIS installer with Start Menu shortcuts

## Pack Specification
See [PACK_FORMAT.md](./PACK_FORMAT.md) for the `catalog.json` and `<packId>.zip` schemas.

## Run Locally
```bash
go test ./...
go tool mygo dev   # runs with app icon & native .app bundle
# or:
go run ./cmd/prep9
```
