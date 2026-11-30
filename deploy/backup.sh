#!/usr/bin/env bash
# Nightly backup of the database and the uploaded pictures, keeping the last
# seven of each. Meant for cron on the server:
#
#   15 3 * * * cd /home/ubuntu/social && deploy/backup.sh >> deploy/backups/backup.log 2>&1
#
# This only protects against mistakes — a bad migration, a deleted row. It
# sits on the same disk as the data, so it does not survive losing the
# machine. Copy deploy/backups somewhere else from time to time.
#
# Sao lưu database và ảnh người dùng tải lên mỗi đêm, giữ bảy bản gần nhất mỗi
# loại. Dùng với cron trên server như dòng ở trên.
#
# Nó chỉ bảo vệ khỏi sai sót — một migration hỏng, một dòng bị xoá. Bản sao
# nằm cùng ổ đĩa với dữ liệu, nên mất máy là mất luôn. Thỉnh thoảng hãy chép
# thư mục deploy/backups sang nơi khác.
set -euo pipefail

cd "$(dirname "$0")/.."
# The project name decides the volume names. "social" is what the compose
# file sets; COMPOSE_PROJECT_NAME overrides it, as it does for compose itself.
#
# Tên project quyết định tên các volume. "social" là tên file compose đặt;
# COMPOSE_PROJECT_NAME ghi đè được, đúng như với chính compose.
PROJECT=${COMPOSE_PROJECT_NAME:-social}
COMPOSE=(docker compose -p "$PROJECT" -f deploy/docker-compose.yml)
OUT=deploy/backups
KEEP=7
STAMP=$(date +%Y%m%d-%H%M%S)

mkdir -p "$OUT"

# Written to a temporary name and renamed at the end, so a dump cut short
# never sits there looking like a good one.
#
# Ghi ra tên tạm rồi mới đổi tên ở cuối, để một bản dump bị cắt ngang không
# bao giờ nằm đó trông như một bản tốt.
# The user and database names are read inside the container, from the same
# variables Postgres was started with. Sourcing deploy/.env here instead
# would break on the first value with a space in it, which compose accepts
# unquoted and bash does not.
#
# Tên user và database được đọc bên trong container, từ chính các biến mà
# Postgres đã khởi động cùng. Source deploy/.env ở đây sẽ hỏng ngay ở giá trị
# đầu tiên có dấu cách, thứ mà compose chấp nhận không cần nháy còn bash thì
# không.
"${COMPOSE[@]}" exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom' \
  > "$OUT/db-$STAMP.dump.part"
mv "$OUT/db-$STAMP.dump.part" "$OUT/db-$STAMP.dump"

docker run --rm -v "${PROJECT}_uploads":/uploads:ro -v "$PWD/$OUT":/out alpine:3.22 \
  tar czf "/out/uploads-$STAMP.tar.gz.part" -C /uploads .
mv "$OUT/uploads-$STAMP.tar.gz.part" "$OUT/uploads-$STAMP.tar.gz"

for pattern in 'db-*.dump' 'uploads-*.tar.gz'; do
  # shellcheck disable=SC2012
  ls -1t "$OUT"/$pattern 2>/dev/null | tail -n +$((KEEP + 1)) | xargs -r rm -f
done

echo "$(date -Is) backup ok: db-$STAMP.dump uploads-$STAMP.tar.gz"
