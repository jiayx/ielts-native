# IELTS Native

A pure-Go native desktop IELTS on Computer (Inspera) mock exam client built with [MyGo](https://github.com/egoist/mygo) (`mygo/ui` + `mygo/audio`, zero WebView, zero cgo).

**This repository is a clean exam engine shell only.** No exam questions, audio recordings, or copyrighted materials are bundled. All exam content is dynamically loaded from decoupled `.zip` packs via **Pack Store** (`catalog.json` subscriptions) or local `.zip` drag-and-drop / import.

## Features
- **Decoupled Pack Store & Local Library**: Subscribe to one or more `catalog.json` URLs (or local paths), download self-contained `.zip` packs with live progress & SHA-256 verification, or drag-and-drop local `.zip` / `.ielts` files directly onto the window.
- **1:1 Official Inspera Exam Shell**:
  - White `56px` header (`IELTS` mark, Candidate ID + 10m/5m alert timer, Fullscreen, `≡ Options`, `Notes` drawer toggle — hidden in Writing)
  - Inset warm-grey `#f1f2ec` Part banner (Listening integrates compact inline audio controls on the right)
  - Resizable 50/50 split pane for Reading & Writing; side-by-side Map + Questions for Listening maps
  - Overlapping highlights (`#754e5a` simple, `#2b52c6` note, `#ed7df8` overlap) + `300px` right-side docked `Notes` drawer
  - White `54px` bottom navigation bar with green/grey top-bar status indicators, active blue outline, and bottom-right `✓` submission tile (no Flag buttons, matching official Inspera `flags-disabled`)
  - Full-screen `Options` overlay with 3 contrast themes (`Black on white`, `White on black`, `Yellow on black`) and 3 text sizes (`Regular`, `Large`, `Extra large`), plus `Cmd+F` / `Ctrl+F` disabled during exam
- **Native Streaming Audio & Word-Synced Review**: Built on `mygo/audio` (pure-Go MP3 streaming, pitch-preserving speed `0.85x–1.25x`, instant seek) with 60fps word-by-word transcript highlighting when `timings.json` is present in the pack.

## Pack Specification
See [PACK_FORMAT.md](./PACK_FORMAT.md) for the `catalog.json` and `<packId>.zip` schemas.

## Run Locally
```bash
go test ./...
go run ./cmd/ielts-native
```
