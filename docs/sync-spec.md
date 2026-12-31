# PhoenixReader — Shared Synchronization & Data Specification (v1)

Đặc tả dữ liệu dùng chung giữa phiên bản **PC (Go + Wails)** và **Android (Kotlin + Jetpack Compose)**. Cả hai nền tảng phải tuân thủ chính xác cấu trúc file, định dạng anchor và thuật toán hợp nhất (conflict merge) dưới đây để đảm bảo đồng bộ không mất dữ liệu qua **Google Drive** và **Box.com**.

---

## 1. Cấu trúc Thư mục trên Cloud Storage

```text
/PhoenixReader/
├── library.json              # Danh mục sách, metadata, kệ sách (collections) và trạng thái xóa
├── books/
│   └── {sha256}.epub         # File sách gốc (immutable theo nội dung SHA-256 hex chữ thường)
├── covers/
│   └── {sha256}.webp         # Ảnh bìa nén WebP (rộng tối đa 400px, ~15–30KB)
└── state/
    └── {sha256}.json         # Tiến độ đọc, highlights, notes và bookmarks riêng từng cuốn
```

---

## 2. Định danh Sách & Chống Trùng lặp (`bookHash`)

- `bookHash`: chuỗi **SHA-256** (64 ký tự hex viết thường) tính trên toàn bộ byte của file sách gốc.
- **Quy tắc Import:**
  1. Tính `bookHash` trước khi lưu.
  2. Nếu `bookHash` đã tồn tại trong SQLite local hoặc `library.json` trên Cloud → không tạo bản ghi mới, không upload lại file; chỉ liên kết đường dẫn local (`localPath`) và đặt `deleted = false` nếu trước đó bị xóa mềm.
  3. Nếu chưa có trên Cloud → đưa vào `sync_queue` để đẩy ngầm `books/{hash}.epub`, `covers/{hash}.webp` và cập nhật `library.json`.
- **Quy tắc Mở / Đọc sách:**
  1. Nếu sách chỉ có trên Cloud (`hasLocalFile = false`) → tải `books/{hash}.epub` về thư mục cache local rồi mở đọc.
  2. Nếu sách có local nhưng `cloudSynced = false` → kiểm tra sự tồn tại của `books/{hash}.epub` trên Cloud; chưa có thì tự đẩy lên ngầm.
  3. Kéo `state/{hash}.json` mới nhất từ Cloud và hợp nhất (merge) với SQLite local.

---

## 3. Schema JSON

### 3.1. `/PhoenixReader/library.json`

```json
{
  "schemaVersion": 1,
  "updatedAt": 1798651420000,
  "collections": [
    {
      "id": "col-uuid-1",
      "name": "Đang đọc",
      "sortOrder": 0,
      "createdAt": 1798650000000,
      "updatedAt": 1798650000000,
      "deleted": false
    }
  ],
  "books": {
    "<sha256>": {
      "hash": "<sha256>",
      "title": "Gen Của Ta Vô Hạn Tiến Hóa",
      "author": "Thanh Không Tẩy Vũ",
      "publisher": "www.dtv-ebook.com",
      "publishedAt": "2022-07-24",
      "identifier": "urn:uuid:5e01ea21-...",
      "language": "vi",
      "subjects": ["full"],
      "tags": [],
      "series": "",
      "seriesIndex": "",
      "format": "epub",
      "fileSize": 4823190,
      "chapterCount": 620,
      "hasCover": true,
      "collectionIds": ["col-uuid-1"],
      "addedAt": 1798650000000,
      "lastReadAt": 1798651400000,
      "progressPercent": 7.2,
      "updatedAt": 1798651400000,
      "deleted": false
    }
  }
}
```

### 3.2. `/PhoenixReader/state/{sha256}.json`

```json
{
  "schemaVersion": 1,
  "bookHash": "<sha256>",
  "updatedAt": 1798651420000,
  "progress": {
    "chapterHref": "Text/chapter073.xhtml",
    "chapterIndex": 72,
    "chapterTitle": "Chương 73: Thuốc Biến Đổi Gen",
    "charOffset": 142,
    "progressPercent": 7.2,
    "textQuote": {
      "prefix": "Lần này Lục Duyên ",
      "exact": "lựa chọn rất rõ ràng.",
      "suffix": " Trong đó thuốc trị liệu"
    },
    "deviceId": "pc-win-01",
    "updatedAt": 1798651400000
  },
  "highlights": [
    {
      "id": "hl-uuid-1",
      "chapterHref": "Text/chapter073.xhtml",
      "chapterIndex": 72,
      "startOffset": 11,
      "endOffset": 39,
      "textQuote": {
        "prefix": "Lần này Lục ",
        "exact": "Duyên lựa chọn rất rõ ràng.",
        "suffix": " Trong đó"
      },
      "style": "highlight",
      "color": "yellow",
      "note": "Đoạn mở đầu chương 73",
      "createdAt": 1798651300000,
      "updatedAt": 1798651350000,
      "deleted": false
    }
  ],
  "bookmarks": [
    {
      "id": "bm-uuid-1",
      "chapterHref": "Text/chapter073.xhtml",
      "chapterIndex": 72,
      "chapterTitle": "Chương 73: Thuốc Biến Đổi Gen",
      "charOffset": 0,
      "excerpt": "Lần này Lục Duyên lựa chọn rất rõ ràng...",
      "createdAt": 1798651320000,
      "updatedAt": 1798651320000,
      "deleted": false
    }
  ]
}
```

#### Các giá trị hợp lệ (Enums)
- `format`: `"epub"` (lộ trình mở rộng: `"txt"`, `"md"`, `"docx"`, `"cbz"`, `"pdf"`, `"mobi"`, `"azw3"`, `"doc"`).
- `highlight.style`: `"highlight"` (tô nền) | `"underline"` (gạch chân) | `"squiggly"` (gạch sóng).
- `highlight.color`: `"red"` | `"yellow"` | `"green"` | `"blue"` | `"purple"`.
- Mọi timestamp dùng **Unix milliseconds (UTC int64)**.

---

## 4. Chuẩn Định vị Cross-Platform (W3C Text Quote Anchor)

Để vị trí đọc và highlight hiển thị chính xác trên cả PC (2 cột) lẫn Android (màn hình dọc) dù đổi cỡ chữ hoặc font:
1. Chuẩn hóa văn bản chương (normalize whitespace) khi tính `charOffset`, `startOffset`, `endOffset`.
2. Luôn lưu kèm `textQuote`:
   - `exact`: đoạn văn bản được chọn (hoặc 24–40 ký tự đầu tiên tại vị trí đọc).
   - `prefix`: tối đa 32 ký tự liền trước.
   - `suffix`: tối đa 32 ký tự liền sau.
3. Khi khôi phục vị trí trên thiết bị đích:
   - Thử khớp trực tiếp tại `[startOffset, endOffset]` nếu nội dung khớp `exact`.
   - Nếu không khớp (do khác cách chuẩn hóa DOM), tìm tất cả vị trí xuất hiện `exact` trong chương, chọn vị trí có điểm tương đồng `prefix`/`suffix` cao nhất và gần `startOffset` nhất.

---

## 5. Thuật toán Hợp nhất (Conflict Merge Rules)

Khi hợp nhất bản ghi **Local (`L`)** và **Remote (`R`)**:

| Đối tượng | Quy tắc hợp nhất |
| :--- | :--- |
| **`progress`** | Chọn bản ghi có `updatedAt` lớn hơn (`L.updatedAt >= R.updatedAt ? L : R`). |
| **`books[hash]`** | So sánh `updatedAt` của metadata; `lastReadAt = max(L.lastReadAt, R.lastReadAt)`; `addedAt = min(L.addedAt, R.addedAt)`; `deleted` theo bản ghi có `updatedAt` mới hơn. |
| **`collections`** | Hợp nhất theo `id`; trùng `id` chọn bản ghi có `updatedAt` mới hơn (tôn trọng tombstone `deleted: true`). |
| **`highlights`** | Hợp nhất theo `id`; trùng `id` chọn bản ghi có `updatedAt` mới hơn (tôn trọng tombstone `deleted: true`). |
| **`bookmarks`** | Hợp nhất theo `id`; trùng `id` chọn bản ghi có `updatedAt` mới hơn (tôn trọng tombstone `deleted: true`). |

---

## 6. Sắp xếp Thư viện Mặc định (Library Default Sort)

- **Hoạt động gần nhất (mặc định):** `MAX(COALESCE(last_read_at, 0), added_at) DESC`
  - Sách vừa đọc xong lập tức lên **Top 1**.
  - Các sách mới import nằm ngay kế tiếp theo thời gian thêm mới nhất.
- Các chế độ sắp xếp tùy chọn: `last_read` · `added_at` · `title` · `author` · `progress`.

---

## 7. Giao thức Ghép nối PC → Android qua Mã QR (QR Sync Pairing v1)

Để thiết bị Android kết nối Cloud ngay lập tức mà không phải nhập tay `Client ID` / `Client Secret` / đăng nhập lại:

- **Định dạng chuỗi mã hóa trong QR:**
  ```text
  phoenixreader://pair?v=1&d=<base64url-json>
  ```
- **Payload JSON bên trong `d`:**
  ```json
  {
    "v": 1,
    "provider": "gdrive",
    "clientId": "xxxx.apps.googleusercontent.com",
    "clientSecret": "GOCSPX-...",
    "refreshToken": "1//0e...",
    "accountEmail": "user@gmail.com",
    "theme": "dark",
    "fontFamily": "inter",
    "fontSize": 18
  }
  ```
- **Bảo mật:**
  - Mã QR được tạo **100% cục bộ (offline)** trên PC, không gửi qua bất kỳ server nào.
  - Tự động ẩn trên màn hình PC sau **60 giây** và cho phép chọn chế độ chỉ gửi `clientId` (không kèm `refreshToken`) nếu muốn đăng nhập lại trên Android.
  - Khi Android quét mã, nếu có `refreshToken`, app đổi trực tiếp sang `access_token` mới và chạy `SyncAll()` ngay lập tức.

