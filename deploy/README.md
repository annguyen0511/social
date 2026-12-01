# Deploy lên Google Cloud (e2-micro miễn phí)

Một VM duy nhất chạy Docker Compose:

```
Internet ──443──▶ Caddy ──/v1──▶ API (1 bản) ──▶ Postgres
                    │                 └──▶ volume uploads
                    └── phục vụ frontend (web/dist)
```

- **Frontend và API dùng chung một tên miền.** Cookie phiên là `SameSite=Lax`, nên nếu tách hai bên ra hai site khác nhau thì trình duyệt không gửi cookie và mọi request đều trả 401.
- **API chỉ chạy đúng một bản**, vì hub realtime nằm trong bộ nhớ của process.
- **Image được GitHub Actions build sẵn** và đẩy lên GHCR. Server 1 GB RAM chỉ việc kéo image về chạy, vì build ngay trên máy đó sẽ hết bộ nhớ.

Chi phí là 0 USD nếu bạn ở trong hạn mức Always Free. Hướng dẫn này dùng Google Cloud, nhưng các bước từ mục 3 trở đi áp dụng y hệt cho mọi VPS chạy Ubuntu trên x86.

---

## 0. Trước khi bắt đầu: để GitHub build image

1. Push code lên nhánh `main`. Workflow [.github/workflows/images.yml](../.github/workflows/images.yml) sẽ tự build hai image `social-api` và `social-web`.
2. Theo dõi tiến trình ở tab **Actions** của repo trên GitHub. Lần đầu mất khoảng 5–10 phút.
3. Khi build xong, **đổi hai image sang Public**, để server kéo về mà không cần đăng nhập:
   - Vào <https://github.com/annguyen0511?tab=packages> và mở `social-api`.
   - Chọn *Package settings* → *Danger Zone* → *Change visibility* → **Public**.
   - Làm tương tự với `social-web`.

Image chỉ chứa code đã có sẵn trong repo public, không chứa bí mật nào. Mọi bí mật nằm trong `deploy/.env` trên server.

## 1. Tạo tài khoản và đặt cảnh báo chi phí

1. Vào <https://console.cloud.google.com>, đăng nhập bằng tài khoản Google và thêm thẻ để xác minh. Google có tặng thêm 300 USD dùng thử trong 90 ngày; phần miễn phí của e2-micro không phụ thuộc vào khoản này và vẫn còn sau khi hết 90 ngày.
2. **Đặt cảnh báo ngân sách ngay:** vào *Billing → Budgets & alerts → Create budget*, đặt mức **1 USD** và bật gửi email cảnh báo. Lỡ chọn nhầm cấu hình tính phí thì bạn biết ngay.

## 2. Tạo VM — chọn đúng từng mục, sai một chỗ là bị tính tiền

Vào *Compute Engine → VM instances → Create instance* (lần đầu phải bấm *Enable* Compute Engine API).

| Mục | Giá trị | Ghi chú |
|---|---|---|
| Region | **us-west1 (Oregon)** | Chỉ ba region `us-west1`, `us-central1`, `us-east1` được miễn phí; Oregon gần Việt Nam nhất trong ba |
| Machine type | **E2 → e2-micro** | |
| Boot disk → OS | **Ubuntu 24.04 LTS (x86/64)** | |
| Boot disk → Type | **Standard persistent disk** | ⚠️ Mặc định là *Balanced*, loại đó **bị tính tiền** |
| Boot disk → Size | **30 GB** | Đây là mức tối đa miễn phí |
| Firewall | Tích **Allow HTTP traffic** và **Allow HTTPS traffic** | |
| Observability / Ops Agent | Bỏ tích | Agent này tốn RAM, mà máy chỉ có 1 GB |

Tạo xong thì ghi lại **External IP** của VM.

## 3. SSH vào máy và tạo swap

Bấm nút **SSH** cạnh VM trong console để mở terminal ngay trên trình duyệt.

Máy chỉ có 1 GB RAM. 2 GB swap làm lưới đỡ, để lúc tải cao Linux đẩy bớt dữ liệu ra đĩa thay vì giết Postgres:

```bash
sudo fallocate -l 2G /swapfile
sudo chmod 600 /swapfile
sudo mkswap /swapfile
sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
free -h      # dòng Swap phải hiện 2.0Gi
```

## 4. Cài Docker và các công cụ cần dùng

Image tối giản của Google Cloud thiếu `cron` (cần cho DuckDNS và backup), thiếu cả trình soạn thảo, có khi thiếu luôn `curl`:

```bash
sudo apt update
sudo apt install -y cron curl git nano
sudo systemctl enable --now cron
```

Rồi cài Docker:

```bash
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker $USER
exit          # đóng cửa sổ SSH rồi mở lại để quyền docker có hiệu lực
```

Kiểm tra lại bằng `docker compose version`.

## 5. Tên miền miễn phí với DuckDNS

1. Đăng nhập <https://www.duckdns.org> bằng tài khoản Google hoặc GitHub.
2. Tạo một subdomain, ví dụ `tenban` (bạn sẽ có `tenban.duckdns.org`), rồi điền **External IP** của VM vào ô *current ip*.
3. Kiểm tra bằng `getent hosts tenban.duckdns.org`. Kết quả phải ra đúng IP của VM.

IP của VM là loại ephemeral, có thể đổi khi bạn dừng rồi bật lại máy. Để DuckDNS tự cập nhật, chạy `crontab -e` và thêm dòng sau (TOKEN lấy ở trang DuckDNS):

```cron
*/5 * * * * curl -s "https://www.duckdns.org/update?domains=tenban&token=TOKEN&ip=" >/dev/null
```

## 6. Tạo App Password cho Gmail

App sẽ gửi mail kích hoạt tài khoản và mail đặt lại mật khẩu từ địa chỉ Gmail của bạn, tối đa khoảng 500 thư mỗi ngày.

1. Bật **xác minh 2 bước** cho tài khoản Google: <https://myaccount.google.com/security>.
2. Vào <https://myaccount.google.com/apppasswords>, tạo một App Password (đặt tên tuỳ ý, ví dụ `social`).
3. Google hiện một chuỗi 16 chữ cái. Chép lại và **bỏ hết dấu cách**. Đây là giá trị `SMTP_PASSWORD`, không phải mật khẩu Gmail của bạn.

## 7. Lấy cấu hình và điền `.env`

```bash
git clone https://github.com/annguyen0511/social.git ~/social
cd ~/social
cp deploy/.env.example deploy/.env

openssl rand -hex 24   # → POSTGRES_PASSWORD
openssl rand -hex 32   # → JWT_SECRET
nano deploy/.env
```

Điền vào `deploy/.env`:
- `SITE_ADDRESS`: tên miền, **không** có `https://`.
- `FRONTEND_URL`, `EXTERNAL_URL`, `CORS_ALLOWED_ORIGINS`: tên miền, **có** `https://`.
- `POSTGRES_PASSWORD`, `JWT_SECRET`: hai giá trị vừa tạo ở trên.
- `SMTP_USERNAME`: địa chỉ Gmail. `SMTP_PASSWORD`: App Password ở bước 6.

Repo là public, nên **tuyệt đối không commit `deploy/.env`**. File này đã nằm trong `.gitignore`.

### Thông báo đẩy (không bắt buộc)

Để người dùng nhận thông báo tin nhắn khi đã đóng tab, tạo một cặp khoá VAPID **một lần duy nhất**:

```bash
docker run --rm ghcr.io/annguyen0511/social-api:latest vapid
```

Chép hai dòng in ra vào `deploy/.env`, rồi điền `VAPID_SUBJECT` bằng email của bạn. **Đừng tạo lại khoá về sau:** đổi khoá là mọi trình duyệt đã bật thông báo đều mất đăng ký, người dùng phải bật lại từ đầu. Để trống ba biến này thì tính năng tự tắt.

## 8. Chạy

```bash
cd ~/social
docker compose -f deploy/docker-compose.yml pull
docker compose -f deploy/docker-compose.yml up -d
docker compose -f deploy/docker-compose.yml ps -a
```

Kết quả đúng là: `migrate` ở trạng thái **Exited (0)**, còn `db`, `api` và `caddy` ở trạng thái **running**.

Kiểm tra thêm:

```bash
docker compose -f deploy/docker-compose.yml logs caddy | grep -i certificate   # Caddy đã lấy được chứng chỉ HTTPS chưa
docker compose -f deploy/docker-compose.yml logs api | tail                    # phải có dòng "mailer ready" với provider "smtp"
free -h                                                                        # xem còn bao nhiêu RAM
```

Cuối cùng, mở `https://tenban.duckdns.org`, đăng ký một tài khoản và kiểm tra hộp thư (cả mục Spam).

## 9. Cập nhật phiên bản mới

Mỗi lần push lên `main`, GitHub build image mới. Khi tab Actions báo xong, chạy trên server:

```bash
cd ~/social
git pull                                              # lấy thay đổi của compose và Caddyfile, nếu có
docker compose -f deploy/docker-compose.yml pull
docker compose -f deploy/docker-compose.yml up -d
docker image prune -f                                 # xoá image cũ cho đỡ tốn đĩa
```

Migration mới tự chạy trước khi API mới khởi động. Nếu migration lỗi, API cũ vẫn giữ nguyên.

**Quay lại một bản cũ:** đặt `IMAGE_TAG=<mã commit đầy đủ>` trong `deploy/.env`, rồi chạy lại `pull` và `up -d`. Lưu ý migration không tự lùi lại; nếu bản mới đã đổi schema thì phải xử lý riêng phần đó.

## 10. Sao lưu

Chạy `crontab -e` và thêm dòng sau để backup lúc 3 giờ 15 mỗi đêm, giữ 7 bản gần nhất:

```cron
15 3 * * * cd $HOME/social && deploy/backup.sh >> deploy/backups/backup.log 2>&1
```

Bản backup nằm cùng ổ đĩa với dữ liệu. Nó cứu được khi lỡ tay xoá nhầm hay migration hỏng, nhưng **không cứu được khi mất cả VM**. Thỉnh thoảng hãy tải về máy của bạn, bằng nút *Download file* trong cửa sổ SSH của Google, hoặc bằng `gcloud compute scp`.

Khôi phục database từ một bản dump:

```bash
docker compose -f deploy/docker-compose.yml exec -T db \
  sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' < deploy/backups/db-XXXX.dump
```

## Khi có sự cố

| Triệu chứng | Nguyên nhân thường gặp |
|---|---|
| `pull` báo `denied` hoặc `unauthorized` | Image trên GHCR vẫn đang Private. Xem lại mục 0 |
| `pull` báo `manifest unknown` | GitHub Actions chưa build xong, hoặc build lỗi. Xem tab Actions |
| Trang không mở được, Caddy báo lỗi chứng chỉ | DNS chưa trỏ đúng IP, hoặc VM chưa tích Allow HTTP/HTTPS |
| Đăng ký báo lỗi 500 | Mail không gửi được: App Password sai hoặc còn dấu cách. Xem `logs api` |
| `api` không khởi động, log báo `a mailer is required` | Thiếu `SMTP_HOST`, `SMTP_USERNAME` hoặc `SMTP_PASSWORD` |
| `migrate` ở trạng thái Exited (1) | Migration lỗi. Xem `logs migrate`; API cũ vẫn chạy |
| Container tự khởi động lại liên tục, `dmesg` có dòng `Out of memory` | Thiếu RAM. Kiểm tra swap đã bật chưa (`free -h`) |
| Thông báo hay tin nhắn không tự hiện ra | Xem `logs caddy` và `logs api`. Đừng đặt Cloudflare proxy hay Quick Tunnel đứng trước Caddy, vì chúng giữ luồng SSE lại |
| Có hoá đơn khác 0 | Kiểm tra lại boot disk phải là **Standard** và region phải là một trong ba region miễn phí |

**Đừng chạy `docker compose down -v`** trên server: lệnh này xoá **toàn bộ volume**, gồm database, ảnh người dùng và chứng chỉ HTTPS. Let's Encrypt giới hạn số lần cấp chứng chỉ, nên xin lại nhiều lần có thể bị khoá tạm thời. Muốn dừng app mà vẫn giữ dữ liệu thì dùng `docker compose -f deploy/docker-compose.yml down`, không kèm `-v`.
