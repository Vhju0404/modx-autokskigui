# MOD X · H TEAM — Auto KS Ký Gửi v2.5.0 (Clean-Room Hybrid Multi-Session)

Tool săn & KS đồ Cửa Hàng Ký Gửi NRO 0ms tầng gói tin (`-44` / `-100`), kiến trúc sạch 100%:
- **Go QLTK Supervisor (`ModX_HTeam_AutoKSKiGui.exe`)**: Web UI `:20297`, Hub TCP NDJSON `:20296`, chia nhịp lệch pha (`stagger`) / chia Tab (`split_tabs`), AES-GCM Vault, giải Captcha tự động, Telegram real-time, bảo trì thông minh dò 60s.
- **Rust Tokio IOCP Multi-Session (`game\nro-swarm.exe`)**: gánh hàng trăm/nghìn acc chế độ **👻 Chạy ẩn tab** trong 1 tiến trình duy nhất (~1 MB RAM/acc, 0 cửa sổ, 0 GDI), bắn lệnh mua `kigui(3)` ngay trong tick nhận packet `-44`/`-100`.
- **`.NET 10` Win32 Client (`game\NroClient250.exe`)**: chế độ **👁 Chạy hiện tab** gọn nhẹ, nạp mật khẩu qua `--stdin-launch` (0 lộ pass trên CLI).

## Cách sử dụng nhanh
1. Giải nén ZIP và mở `ModX_HTeam_AutoKSKiGui.exe`.
2. Thêm tài khoản + cấu hình Rule săn đồ (ID vật phẩm, giá trần Vàng/Ngọc, đơn giá/tổng giá, sao/chỉ số).
3. Bấm **Chạy** → chọn **[1] 👁 Chạy hiện tab** (xem trực tiếp) hoặc **[2] 👻 Chạy ẩn tab** (Rust IOCP siêu nhẹ cho VPS 24/7).

## Thông tin chính chủ
- Website: https://antibug.online
- GitHub: https://github.com/Vhju0404/modx-autokskigui
- Zalo hỗ trợ / mua Proxy: `0961.916.167`
