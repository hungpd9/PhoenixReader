<div align="center">

<img src="docs/assets/phoenix-icon.png" alt="Logo PhoenixReader" width="112" height="112" />

# PhoenixReader

**Ứng dụng đọc sách điện tử hiện đại, nhẹ, mượt mà cho PC & Android — xây dựng bằng Go, Vue 3 và Native Kotlin.**

🌐 [English](README.md) · **Tiếng Việt**

[![License: MIT](https://img.shields.io/badge/License-MIT-amber.svg)](LICENSE)
[![PC Stack](https://img.shields.io/badge/PC-Go%20%2B%20Wails%20v2%20%2B%20Vue%203-00ADD8?logo=go&logoColor=white)](#kiến-trúc-dự-án)
[![Android Stack](https://img.shields.io/badge/Android-Kotlin%20%2B%20Jetpack%20Compose-7F52FF?logo=kotlin&logoColor=white)](#kiến-trúc-dự-án)
[![Cloud Sync](https://img.shields.io/badge/Sync-Google%20Drive%20%26%20Box-34A853)](#lộ-trình-phát-triển)

</div>

---

## ✨ Điểm nổi bật của PhoenixReader

PhoenixReader hướng tới trải nghiệm đọc sách **tối giản, mượt mà, nhẹ tài nguyên và tập trung hoàn toàn vào việc đọc** trên cả PC Windows và điện thoại Android — không nặng nề như Electron và không cần thuê server trung gian.

- **Bản PC Windows chỉ 1 file `.exe` duy nhất (~15 MB):** Dùng **Go + Wails v2** (tận dụng WebView2 sẵn có của Windows) + **Vue 3 + Tailwind CSS v4** và SQLite thuần Go (`modernc.org/sqlite`, không cần CGO).
- **Bản Android 100% Native (Phase 5):** Xây dựng bằng **Kotlin + Jetpack Compose** kết hợp **Media3 Foreground Service** giúp lật trang mượt 120fps và nghe TTS ổn định khi tắt màn hình.
- **Tự lưu trữ trên Cloud cá nhân (Không cần Server riêng):** Đồng bộ file sách, tiến độ đọc, highlight, ghi chú và bookmark trực tiếp qua **Google Drive** hoặc **Box.com**, chống trùng lặp theo `SHA-256` và tự động hợp nhất chống xung đột.
- **Font chữ không chân sắc nét, tối ưu tiếng Việt:** Nhúng sẵn offline **Inter Variable** và **Be Vietnam Pro** giúp hiển thị đồng nhất trên mọi thiết bị.

---

## 🚀 Tính năng

### ✅ Đã hoàn thiện (Bản PC — Windows)
- **Giao diện Thư viện tối giản & hiện đại:**
  - Thanh tiêu đề Frameless gọn nhẹ với ô tìm kiếm, nút `+` thêm sách, kéo thả `.epub` trực tiếp và chế độ chọn nhiều.
  - Hỗ trợ **Grid View (Lưới)** & **List View (Danh sách)**, tạo **Kệ sách / Bộ sưu tập**, và **Gom nhóm** theo trạng thái đọc hoặc tác giả.
  - Sắp xếp mặc định thông minh: **sách đọc gần nhất luôn đứng Top 1**, tiếp nối ngay sau là các sách mới thêm gần nhất, kèm tùy chọn sắp xếp theo Tên, Tác giả, Tiến độ, Ngày thêm.
  - **Chống trùng lặp tự động theo `SHA-256`** khi import sách.
- **Chi tiết sách, Sửa siêu dữ liệu & Xóa chi tiết:**
  - Xem và chỉnh sửa đầy đủ siêu dữ liệu: Tiêu đề, Tác giả, Nhà xuất bản, Ngày xuất bản, **Ngôn ngữ**, Định danh (ISBN/UUID), Chủ đề, Thẻ, Bộ sách & Số thứ tự, Mô tả.
  - **Xuất file sách (`.epub`)** và **Xuất toàn bộ Highlights & Ghi chú sang Markdown (`.md`)**.
  - **Xóa tùy biến linh hoạt:** chọn xóa *chỉ trên máy (Local)* hay *cả máy và Cloud*; chọn *chỉ xóa sách (giữ lại ghi chú/highlight/bookmark)* hay *xóa sạch dữ liệu đọc*.
- **Trình đọc sách 2 cột mượt mà:**
  - Hiển thị **2 cột song song (2-page spread)** trên màn hình rộng (tự co về 1 cột khi thu nhỏ) và hỗ trợ chế độ cuộn dọc.
  - Thanh bên trái có thể ẩn/hiện và **Ghim (`Pin`)** với 3 tab đáy: **Mục lục** (kèm số trang & mốc `Vị trí hiện tại`), **Highlights & Ghi chú**, **Bookmarks** cùng **Tìm kiếm toàn văn** trong sách.
  - **4 chủ đề đọc:** Tối xám than (`#1c1c1e`), Đen OLED, Giấy vàng Sepia, Sáng — tùy chỉnh font, cỡ chữ, giãn dòng.
  - **Lịch sử 15 mốc vị trí đọc / cuốn:** Nút Quay lại (`Alt+←`), Tiến tới (`Alt+→`) và menu 15 mốc gần nhất giúp chống lỡ tay bấm nhầm chuyển trang/chương.
  - **Bookmark đổi màu trực quan:** Nút đánh dấu tô màu vàng khi trang hiện tại đã được bookmark, bấm lại để bỏ.
- **Menu nổi 2 hàng khi bôi đen văn bản:**
  - **Sao chép (Copy)**, **Highlight** (3 kiểu: *Tô nền, Gạch chân, Gạch sóng* × 5 màu), **Ghi chú (Note)**, **Tìm trong sách** và **Dịch miễn phí**.
  - **Dịch thuật miễn phí chạy ở Go backend (không lỗi CORS):** Hỗ trợ cả **Google Translate** và **Microsoft Translate**, chuyển đổi 1 chạm, tự động fallback và cache kết quả.
  - Neo highlight chuẩn **W3C Text Quote** (`prefix`, `exact`, `suffix` + offset) nên không bị lệch khi đổi cỡ chữ hay đồng bộ sang máy khác.
- **Cài đặt Lưu trữ & Chế độ Portable:**
  - Xem thống kê dung lượng thực tế (Sách / Ảnh bìa / Database) và mở nhanh thư mục bằng Explorer.
  - **Đổi thư mục lưu trữ tùy ý** (tự động di chuyển dữ liệu an toàn, tránh đầy ổ C:) hoặc bật **Chế độ Portable 1-click** lưu toàn bộ vào `PhoenixReaderData\` ngay cạnh `PhoenixReader.exe` (xóa thư mục app là sạch 100%, không rác `AppData`).

### 🗺️ Lộ trình phát triển
- **Phase 3 — Đồng bộ Cloud (Google Drive & Box.com):** OAuth 2.0 PKCE, tự kiểm tra & đẩy sách chưa có trên Cloud khi import/mở sách, tải lười (`☁↓`), merge chống xung đột theo [sync-spec.md](docs/sync-spec.md), và **tạo link chia sẻ có thời hạn từ Cloud**.
- **Phase 4 — Text-to-Speech (Bản PC):** Kết hợp **Edge Neural TTS** (giọng đọc tiếng Việt/Anh tự nhiên + highlight theo câu/từ) và Windows SAPI offline.
- **Phase 5 — Ứng dụng Android Native (Kotlin + Jetpack Compose):** Đồng bộ 2 chiều hoàn chỉnh với PC + `Foreground Service` & `MediaSession` nghe TTS khi tắt màn hình / điều khiển qua tai nghe Bluetooth.
- **Phase 6 — Mở rộng Đa định dạng & Đóng gói Release:** Bổ sung đầy đủ các định dạng sách phổ biến và phát hành gói cài đặt Windows/Android.

---

## 📚 Định dạng sách hỗ trợ

| Định dạng | Trạng thái | Hướng kỹ thuật triển khai |
| :--- | :--- | :--- |
| **EPUB (2 & 3)** | ✅ Đã hỗ trợ | Parser thuần Go (ZIP/OPF/NCX/Nav) + ước lượng trang siêu nhanh từ header ZIP + cache SQLite |
| **TXT** | ✅ Đã hỗ trợ | Parser thuần Go, tự nhận diện UTF-8/UTF-16 và tự tách chương (`Chương X`, `Chapter X`) |
| **Markdown (`.md`)** | ✅ Đã hỗ trợ | Render thuần Go bằng `goldmark` (GFM), tự sinh mục lục từ tiêu đề `#` / `##` |
| **DOCX** | ✅ Đã hỗ trợ | Parse thuần Go OOXML (`word/document.xml`), giữ tiêu đề, đoạn văn và hình ảnh nhúng |
| **CBZ** | ✅ Đã hỗ trợ | Đọc truyện tranh / sách ảnh nén ZIP sắp xếp tự nhiên & tự lấy trang đầu làm bìa |
| **PDF** | ✅ Đã hỗ trợ | Nhúng `pdf.js` sắc nét (1 trang / 2 trang song song + phóng to/thu nhỏ) |
| **MOBI / AZW3 (KF8)** | ✅ Đã hỗ trợ | Parser thuần Go (PalmDOC + EXTH, không DRM), trích xuất ảnh bìa & ảnh nội dung |
| **DOC (Word 97–2003)** | ✅ Cơ bản | Trích xuất văn bản UTF-16LE thuần Go cho file `.doc` cũ |

---

## 🏗️ Kiến trúc dự án

```text
PhoenixReader/
├── docs/
│   ├── assets/phoenix-icon.png   # Biểu tượng ứng dụng
│   └── sync-spec.md              # Đặc tả dữ liệu đồng bộ chung giữa PC và Android
├── pc/                           # Ứng dụng PC Windows (Go 1.26 + Wails v2 + Vue 3 + Tailwind v4)
│   ├── internal/
│   │   ├── db/                   # SQLite thuần Go, migration, lịch sử 15 mốc, xóa chi tiết
│   │   ├── epub/                 # Parser EPUB 2/3, AssetServer ảnh, tìm kiếm toàn văn
│   │   ├── library/              # Import, chống trùng SHA-256, cache metadata, xuất EPUB/Markdown
│   │   ├── storage/              # Đổi thư mục lưu trữ an toàn & Chế độ Portable
│   │   └── translate/            # Google Translate Free & Microsoft Translate Free + fallback
│   └── frontend/                 # Vite + Vue 3 + Pinia + Tailwind v4 + Inter / Be Vietnam Pro
└── android/                      # Ứng dụng Android Native (Kotlin + Jetpack Compose — Phase 5)
```

---

## 🛠️ Hướng dẫn Build từ mã nguồn (PC)

### Yêu cầu môi trường
- **Go** `1.24+` (đã kiểm thử trên `1.26.1`)
- **Wails CLI** `v2.12+` (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **Bun** `1.1+` (hoặc Node.js `20+`)
- **Windows 10/11** (có sẵn WebView2 Runtime)

### Chạy phát triển & Build
```bash
cd pc

# Chạy toàn bộ unit tests Go
go test -v ./...

# Chạy chế độ phát triển (hot-reload)
wails dev

# Build file thực thi Windows độc lập (pc/build/bin/PhoenixReader.exe)
wails build
```

---

## 📄 Giấy phép & Pháp lý

Phát hành theo giấy phép **MIT License**. Xem [LICENSE](LICENSE), [Chính sách Quyền riêng tư](https://hungpd9.github.io/PhoenixReader/privacy) và [Điều khoản Sử dụng](https://hungpd9.github.io/PhoenixReader/terms).
