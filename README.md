<div align="center">

<img src="docs/assets/phoenix-icon.png" alt="PhoenixReader Logo" width="112" height="112" />

# PhoenixReader

**A lightweight, modern, local-first cross-platform ebook reader for PC & Android — built with Go, Vue 3, and Native Kotlin.**

🌐 **English** · [Tiếng Việt](README.vi.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-amber.svg)](LICENSE)
[![PC Stack](https://img.shields.io/badge/PC-Go%20%2B%20Wails%20v2%20%2B%20Vue%203-00ADD8?logo=go&logoColor=white)](#architecture)
[![Android Stack](https://img.shields.io/badge/Android-Kotlin%20%2B%20Jetpack%20Compose-7F52FF?logo=kotlin&logoColor=white)](#architecture)
[![Cloud Sync](https://img.shields.io/badge/Sync-Google%20Drive%20%26%20Box-34A853)](#cloud-sync--storage)

</div>

---

## ✨ Why PhoenixReader?

PhoenixReader is designed for readers who want a **fast, minimal, distraction-free reading experience** across Windows PC and Android without Electron bloat, mandatory paid servers, or cluttered interfaces.

- **Single lightweight Windows binary (~15 MB):** Powered by **Go + Wails v2** (native WebView2) + **Vue 3 + Tailwind CSS v4**, with pure-Go SQLite (`modernc.org/sqlite`, zero CGO).
- **Native Android experience (Phase 5):** Built with **Kotlin + Jetpack Compose** + **Media3 Foreground Service** for smooth 120fps reading and lock-screen background TTS.
- **Bring Your Own Cloud (No backend server required):** Sync books, reading progress, highlights, notes, and bookmarks directly via **Google Drive** or **Box.com** using SHA-256 deduplication and conflict-free merging.
- **Crisp sans-serif typography out of the box:** Self-hosted **Inter Variable** & **Be Vietnam Pro** embedded offline for identical rendering across devices.

---

## 🚀 Features

### ✅ Available Now (PC — Windows)
- **Modern Library View:**
  - Frameless minimalist titlebar with unified search, quick `+` import, drag-and-drop `.epub`, and multi-select.
  - **Grid View** & **List View**, **Collections / Bookshelves**, and **Grouping** (by reading status or author).
  - Smart default sorting: **most recently read book at #1**, followed immediately by newly added books (`MAX(last_read_at, added_at) DESC`), plus sort by Title, Author, Progress, Added date.
  - **SHA-256 deduplication** prevents duplicate book imports automatically.
- **Book Details, Metadata Editor & Granular Delete:**
  - Inspect & edit full book metadata: Title, Author, Publisher, Published Date, Language, Identifier (ISBN/UUID), Subjects, Tags, Series & Index, Description.
  - Export `.epub` copy or export all Highlights & Notes to **Markdown (`.md`)**.
  - **Granular Delete:** choose *Local only* vs *Local + Cloud*, and *Keep reading data* vs *Wipe highlights/notes/bookmarks/history*.
- **Smooth 2-Column Paginated Reader:**
  - Desktop **2-column book spread** (auto-adapts to 1-column on narrow windows) + vertical scroll mode.
  - Collapsible & pinnable (`Pin`) sidebar with **TOC + page numbers + Current Location badge**, **Highlights & Notes**, **Bookmarks**, and **Full-Text Search**.
  - **4 Reading Themes:** Charcoal Dark (`#1c1c1e`), OLED Black, Sepia Paper, Light — with customizable font, size, and line height.
  - **15-Entry Navigation Jump History:** Undo (`Alt+←`), Redo (`Alt+→`), and history dropdown to recover instantly from accidental page/chapter jumps.
  - **Active Bookmark Toggle:** Filled amber indicator when the current page is bookmarked.
- **2-Row Floating Selection Popover:**
  - **Copy**, **Highlight** (3 styles: *Fill, Solid Underline, Wavy Underline* × 5 colors), **Note**, **Search in book**, and **Free Translation**.
  - **Built-in Free Translator (Go backend, zero CORS):** Switch seamlessly between **Google Translate** and **Microsoft Translate** with automatic fallback and local caching.
  - Highlights are anchored with **W3C Text Quote** (`prefix`, `exact`, `suffix` + offsets) so they survive font/layout changes and cross-device sync.
- **Flexible Storage & Portable Mode:**
  - View real-time disk usage breakdown (Books / Covers / SQLite DB) and open the folder in Explorer.
  - Relocate the storage directory safely (auto-migrates SQLite + books + covers) or enable **1-click Portable Mode** (`PhoenixReaderData\` right beside `PhoenixReader.exe`).

### 🗺️ Roadmap
- **Phase 3 — Cloud Sync (Google Drive & Box.com):** OAuth 2.0 PKCE, auto-check & auto-push on import/open, lazy cloud download (`☁↓`), conflict-free JSON merge (`docs/sync-spec.md`), and **expiring Cloud share links**.
- **Phase 4 — Hybrid Text-to-Speech (PC):** Online **Edge Neural TTS** (with word/sentence synchronized highlighting) + offline Windows SAPI fallback.
- **Phase 5 — Native Android App (Kotlin + Jetpack Compose):** Full two-way sync with PC + Android `Foreground Service` & `MediaSession` for lock-screen / Bluetooth TTS playback.
- **Phase 6 — Multi-Format Support & Releases:** Expanded ebook/document format parsers and automated Windows/Android releases.

---

## 📚 Supported Ebook Formats

| Format | Status | Implementation Strategy |
| :--- | :--- | :--- |
| **EPUB (2 & 3)** | ✅ Supported | Pure Go ZIP/OPF/NCX/Nav parser + fast ZIP-header pagination + SQLite metadata cache |
| **TXT** | ✅ Supported | Pure Go parser with UTF-8/UTF-16 detection & smart Vietnamese/English chapter splitting |
| **Markdown (`.md`)** | ✅ Supported | Pure Go (`goldmark` GFM) HTML rendering with automatic heading TOC |
| **DOCX** | ✅ Supported | Pure Go OOXML (`word/document.xml`) parser extracting headings, paragraphs & embedded images |
| **CBZ** | ✅ Supported | Pure Go ZIP comic/image reader with natural page sorting & auto-cover |
| **PDF** | ✅ Supported | Embedded `pdf.js` high-DPI 1-page / 2-page spread & zoom controls (PC) |
| **MOBI / AZW3 (KF8)** | ✅ Supported | Pure Go DRM-free PalmDOC / EXTH parser with cover & embedded image extraction |
| **DOC (Legacy 97–2003)** | ✅ Basic Text | Pure Go UTF-16LE text extractor for legacy `.doc` files |

---

## 🏗️ Architecture

```text
PhoenixReader/
├── docs/
│   ├── assets/phoenix-icon.png   # Application emblem
│   └── sync-spec.md              # Shared JSON sync & W3C anchor specification (PC ↔ Android)
├── pc/                           # Windows PC app (Go 1.26 + Wails v2 + Vue 3 + Tailwind v4)
│   ├── internal/
│   │   ├── db/                   # Pure-Go SQLite schema, migrations, history, granular delete
│   │   ├── epub/                 # EPUB 2/3 parser, asset server, full-text search
│   │   ├── library/              # Import, SHA-256 dedup, metadata cache, Markdown/EPUB export
│   │   ├── storage/              # Custom storage folder, safe migration & Portable mode
│   │   └── translate/            # Free Google & Microsoft Translate client with fallback
│   └── frontend/                 # Vite + Vue 3 + Pinia + Tailwind v4 + Inter / Be Vietnam Pro
└── android/                      # Native Kotlin + Jetpack Compose app (Phase 5)
```

---

## 🛠️ Build from Source (PC)

### Prerequisites
- **Go** `1.24+` (tested with `1.26.1`)
- **Wails CLI** `v2.12+` (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **Bun** `1.1+` (or Node.js `20+`)
- **Windows 10/11** (WebView2 Runtime is built-in)

### Development & Build
```bash
cd pc

# Run Go unit tests
go test -v ./...

# Run in hot-reload dev mode
wails dev

# Build standalone Windows production executable (pc/build/bin/PhoenixReader.exe)
wails build
```

---

## 📄 License & Legal

Distributed under the **MIT License**. See [LICENSE](LICENSE), [Privacy Policy](https://hungpd9.github.io/PhoenixReader/privacy), and [Terms of Service](https://hungpd9.github.io/PhoenixReader/terms).
