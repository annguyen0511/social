# syntax=docker/dockerfile:1

# API and the goose binary that migrates for it, in one image. The compose
# file runs it twice: once as a one-shot migration, then as the server — so
# the schema and the code that expects it always come from the same build.
#
# API cùng binary goose chạy migration cho nó, trong một image. File compose
# chạy image này hai lần: một lần để migrate rồi thoát, một lần làm server —
# nên schema và code trông đợi schema đó luôn tới từ cùng một bản build.

FROM golang:1.27-alpine AS build
WORKDIR /src

# Dependencies before source, so a code change does not redownload modules.
# Thư viện trước mã nguồn, để sửa code không phải tải lại module.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

# docs/ is generated rather than committed, and the API imports it.
# docs/ được sinh ra chứ không commit, mà API lại import nó.
RUN go tool swag init -g ./api/main.go -d cmd,internal

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vapid ./cmd/vapid
RUN CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.27.3

FROM alpine:3.22

# ca-certificates for the TLS handshake with Gmail; tzdata so logs and
# timestamps can follow TZ if it is set.
#
# ca-certificates cho bắt tay TLS với Gmail; tzdata để log và mốc thời gian
# theo được TZ nếu có đặt.
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 10001 app \
 && mkdir -p /data/uploads \
 && chown app /data/uploads

COPY --from=build /out/api /out/goose /out/vapid /usr/local/bin/
COPY cmd/migrate/migrations /app/migrations

# Not root. The uploads volume is created from this image's /data/uploads on
# first start, so it inherits the ownership set above.
#
# Không chạy bằng root. Volume uploads được tạo từ /data/uploads của image này
# ở lần chạy đầu, nên nó thừa hưởng quyền sở hữu đặt ở trên.
USER app

ENV ADDR=:8080 \
    UPLOAD_DIR=/data/uploads

EXPOSE 8080
CMD ["api"]
