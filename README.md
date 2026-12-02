<p align="center">
  <img src="icon/icon.png" alt="Prep9" width="96" height="96" />
</p>

<h1 align="center">Prep9</h1>

<p align="center">
  A lightweight, distraction-free IELTS on Computer practice &amp; review desktop app for macOS and Windows.
</p>

<p align="center">
  <b>English</b> · <a href="./README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/jiayx/prep9/releases">Download</a> ·
  <a href="#how-to-add-test-packs">Add Test Packs</a> ·
  <a href="./PACK_FORMAT.md">Pack Format</a>
</p>

---

## Screenshots

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/library.png" alt="Test Library" width="100%" /><br/>
      <sub><b>Test Library</b></sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/store.png" alt="Pack Store" width="100%" /><br/>
      <sub><b>Pack Store</b></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/exam.png" alt="Exam Interface" width="100%" /><br/>
      <sub><b>Exam Interface (Split-Pane &amp; Highlights)</b></sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/review.png" alt="Reading Review" width="100%" /><br/>
      <sub><b>Review &amp; Bidirectional Evidence Locate</b></sub>
    </td>
  </tr>
</table>

## Highlights

- **Authentic Computer-Delivered Exam Feel**: Split-pane Reading & Writing, countdown alerts, bottom question navigation, 3 text sizes, and 3 high-contrast themes designed to mirror the real test day experience.
- **Full IELTS Question Types**: Multiple choice, True/False/Not Given, Yes/No/Not Given, fill-in-the-blanks, matching tables, plus smooth drag-and-drop for List of Headings and Summary Word Banks.
- **Highlights & Notes**: Select any text to highlight or attach a note, with layered highlight colors and a side Notes drawer to review everything in one place.
- **Focused Review & Listening Practice**:
  - **Two-Way Locate**: Click `Locate` on any answer explanation to jump straight to the evidence sentence in the passage, or click a `Q#` badge in the passage to jump back to its explanation.
  - **Structured Explanations**: Clear separation of passage location, evidence quote, translation, and explanation.
  - **Listening Review**: Variable playback speed (`0.85x–1.25x`) without pitch distortion, click-to-seek timestamps, and synced transcript highlighting.
- **Fast & Offline-First**: Tiny native desktop footprint with instant startup, full offline practice after downloading packs, and automatic progress saving.

## Download

Grab the latest build from [GitHub Releases](https://github.com/jiayx/prep9/releases):

- **macOS (Apple Silicon & Intel Universal)**: Download `prep9-*-macos-universal.dmg`, open it, and drag `Prep9.app` into **Applications**.
  > If macOS shows an "unverified developer" or "damaged" warning on first launch, run once in Terminal:
  > ```bash
  > xattr -cr "/Applications/Prep9.app"
  > ```
- **Windows (Portable)**: Download `prep9-*-windows-amd64-portable.exe` and double-click to run directly (data is stored in `%APPDATA%\prep9`).
- **Windows (Installer)**: Download `prep9-*-windows-amd64-setup.exe` for a standard setup wizard with Start Menu shortcuts.

## How to Add Test Packs

Prep9 lets you manage your own test library in two ways:

### Option 1: Subscribe to a Source in Pack Store (Recommended)
1. Open **Pack Store** from the sidebar and click **Sources** in the top-right corner.
2. Paste a `catalog.json` URL (or local file path) and click **Add Source**.
3. Filter by `Part`, `Frequency`, or `Month` and click **Download**. Downloaded packs appear immediately in **Library**.

> **Example Public Reading Pack Source**:
> ```text
> https://github.com/jiayx/prep9/releases/download/packs-ielts-practice/catalog.json
> ```

### Option 2: Import a Local `.zip` Pack
- Drag and drop any `.zip` / `.ielts` pack directly onto the Prep9 window, or
- Click **+ Import .zip** in **Test Library** to pick a file.

Want to create your own packs or host a custom catalog? See [PACK_FORMAT.md](./PACK_FORMAT.md).

## Run from Source

```bash
go test ./...
go tool mygo dev
```
