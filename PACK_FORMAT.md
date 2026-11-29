# IELTS Native Pack Format Specification (`v1`)

`ielts-native` is a pure-Go native exam client shell built with [MyGo](https://github.com/egoist/mygo).
**No exam questions, audio, or copyrighted assets are bundled in this repository.**
All exam content is loaded dynamically from self-contained `.zip` (or `.ielts`) packs, either subscribed via a remote `catalog.json` store URL or imported from local `.zip` files.

---

## 1. Store Catalog (`catalog.json`)

A catalog is a lightweight JSON index hosted at any HTTP(S) URL (e.g. Cloudflare R2, S3/OSS, GitHub Releases, NAS, or local HTTP server). Users may subscribe to one or more catalog URLs in the client's **Store** tab.

```json
{
  "schemaVersion": 1,
  "sourceName": "My IELTS Pack Store",
  "updatedAt": "2026-11-27T00:00:00Z",
  "packs": [
    {
      "id": "cam11-t1",
      "kind": "full-test",
      "book": "Cambridge IELTS 11",
      "testNumber": 1,
      "title": "Cambridge IELTS 11 — Test 1",
      "year": 2016,
      "version": "1.0.0",
      "sizeBytes": 31800000,
      "sha256": "optional-lowercase-hex-sha256",
      "tags": ["Academic", "Hiring a Public Room", "Fiddy Heritage Farm"],
      "downloadUrl": "https://example.com/packs/cam11-t1.zip"
    }
  ]
}
```

### Supported `kind` Values
- `full-test`: Full Listening + Reading + Writing mock test (40 L + 40 R + 2 W tasks).
- `reading-pack`: Reading-only practice pack (e.g. single or multiple high-frequency reading passages).
- `listening-pack`: Listening-only practice pack.

---

## 2. Single Pack Archive (`<packId>.zip`)

Each pack is a standard ZIP archive with the following layout at the archive root:

```text
cam11-t1.zip
├── manifest.json          # Required: pack metadata & schemaVersion
├── test.json              # Required: structured test content (see schema below)
├── timings.json           # Optional: word-level forced alignment timestamps per listening part
├── audio/                 # Optional: original MP3 recordings referenced by test.json
│   ├── p1.mp3
│   ├── p2.mp3
│   ├── p3.mp3
│   └── p4.mp3
└── images/                # Optional: diagrams, maps, and Writing Task 1 charts
    ├── l2-map.png
    └── w1-chart.png
```

All media paths inside `test.json` (`audioUrl`, `imageUrl`) are **pack-relative** (e.g. `"audio/p1.mp3"`, `"images/l2-map.png"`).

### `manifest.json`
```json
{
  "schemaVersion": 1,
  "id": "cam11-t1",
  "kind": "full-test",
  "book": "Cambridge IELTS 11",
  "testNumber": 1,
  "title": "Cambridge IELTS 11 — Test 1",
  "year": 2016,
  "version": "1.0.0",
  "tags": ["Academic"]
}
```

### `timings.json` (Optional, for Word-Synced Listening Review)
Maps each listening part number (`"1"`–`"4"`) to an array matching `part.transcript` 1:1:
```json
{
  "1": [
    {
      "s": 184.28,
      "e": 185.10,
      "w": [[184.28, 185.10]]
    }
  ]
}
```
- `s` / `e`: line start/end in seconds (`s <= e`, monotonically ordered across transcript lines).
- `w`: per-whitespace-word `[startSec, endSec]` pairs matching `strings.Fields(line.Text)`.
- **Producer Data Contract**: Pack generators (e.g. Whisper forced-alignment pipelines) are responsible for sanitizing ASR output before packaging — every word entry should have strictly positive duration (`startSec < endSec`) and strictly increasing `startSec` within each line (no zero-duration `[t, t]` or tied-start clusters). The client renders timestamps directly without mutating or heuristically repairing malformed alignment data.

---

## 3. Local Installation Layout

When downloaded from a catalog or imported locally, `ielts-native` extracts packs into the OS user data directory:
- **macOS**: `~/Library/Application Support/ielts-native/packs/<packId>/`
- **Windows**: `%AppData%\ielts-native\packs\<packId>\`
- **Linux**: `~/.local/share/ielts-native/packs/<packId>/`

User state (subscribed catalog URLs, exam attempts, saved annotations/notes, and display preferences) is persisted cleanly in `state.json` inside the same data directory.
