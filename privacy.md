---
title: Privacy Policy — PhoenixReader
---

# Privacy Policy — PhoenixReader

**Effective Date:** December 31, 2026  
**Application:** PhoenixReader (PC & Android)  
**Homepage:** https://hungpd9.github.io/PhoenixReader/  
**Contact:** hungpd9@gmail.com

---

## 1. Overview (Local-First, Zero Backend Server)

PhoenixReader is an open-source, local-first ebook reader designed for Windows PC and Android. **PhoenixReader does not operate any central backend server, does not collect analytics, and does not store your books or personal data on third-party servers.**

All books, reading history, highlights, notes, bookmarks, and OAuth tokens are stored exclusively:
1. Locally on your own device (PC / Android), and
2. Optionally, inside your own personal cloud storage (**Google Drive** or **Box.com**) when you explicitly enable Cloud Sync.

---

## 2. Google User Data Accessed

When you choose to connect **Google Drive** in PhoenixReader, the application requests only the minimum OAuth 2.0 scopes required:

- **`https://www.googleapis.com/auth/userinfo.email`**: Used solely to display your connected email address inside the app's Cloud Sync settings.
- **`https://www.googleapis.com/auth/drive.file`**: Grants access **only** to files and folders created or explicitly opened by PhoenixReader (stored inside your `/PhoenixReader/` folder on Google Drive). PhoenixReader cannot read, list, or modify any other files in your Google Drive.

### How Your Data Is Used
- Synchronizing your ebook files, covers, reading progress, highlights, notes, bookmarks, and collections between your own PC and Android devices.
- Optionally creating a share link for a specific book file only when you explicitly click "Share" inside the app.

### Google API Services User Data Policy (Limited Use)
PhoenixReader's use and transfer of information received from Google APIs strictly adhere to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the **Limited Use** requirements:
- We **never** sell, rent, or share your Google user data with third parties.
- We **never** use your data for advertising, profiling, or AI/ML model training.
- OAuth tokens are stored strictly on your local device (`cloud_auth.json` on PC / encrypted local storage on Android) and are never transmitted to any external server other than Google's official OAuth/Drive APIs.

---

## 3. Data Retention & Deletion

You remain in complete control of your data at all times:
- **Disconnect in App:** Go to *Settings → Cloud Sync → Disconnect* to immediately remove stored OAuth tokens from your device.
- **Revoke Access via Google:** Visit [Google Account Permissions](https://myaccount.google.com/permissions) and remove PhoenixReader at any time.
- **Delete Cloud Data:** Delete the `/PhoenixReader/` folder directly in your Google Drive, or use PhoenixReader's *Delete on Local & Cloud* option.

---

## 4. Chính sách Quyền riêng tư (Tóm tắt Tiếng Việt)

- **Không có máy chủ trung gian:** PhoenixReader lưu toàn bộ sách, tiến độ đọc, highlights, ghi chú, bookmark và token đăng nhập ngay trên thiết bị của bạn và trong thư mục `/PhoenixReader/` trên Google Drive của chính bạn.
- **Quyền truy cập tối thiểu (`drive.file` & `userinfo.email`):** Ứng dụng chỉ đọc/ghi các file do chính PhoenixReader tạo trong `/PhoenixReader/`, không truy cập bất kỳ file cá nhân nào khác trên Google Drive.
- **Không thu thập, không bán dữ liệu, không quảng cáo.** Bạn có thể ngắt kết nối và thu hồi quyền truy cập bất kỳ lúc nào tại [myaccount.google.com/permissions](https://myaccount.google.com/permissions).
- **Liên hệ:** hungpd9@gmail.com
