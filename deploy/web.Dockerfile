# syntax=docker/dockerfile:1

# The frontend, built and baked into the Caddy image that serves it and sits
# in front of the API. One image for the edge means a release can never pair
# a new page with an old proxy config, or the other way round.
#
# Frontend, build xong rồi nhúng thẳng vào image Caddy — thứ vừa phục vụ nó
# vừa đứng trước API. Một image cho lớp ngoài cùng nghĩa là một bản phát hành
# không bao giờ ghép trang mới với cấu hình proxy cũ, hay ngược lại.

FROM node:26-alpine AS build
WORKDIR /web

# Pinned to the version the lockfile was written with, so the install here
# resolves exactly what it resolves on a developer's machine.
#
# Ghim đúng phiên bản đã tạo ra lockfile, để lần cài ở đây ra đúng thứ mà
# máy của người phát triển cài ra.
RUN npm install -g pnpm@12.10.1

COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

COPY web/ ./

# VITE_API_URL stays unset: the page and the API share one origin behind
# Caddy, so every call is a same-origin /v1 path, as it is in development.
#
# VITE_API_URL để trống: trang và API dùng chung một origin sau Caddy, nên mọi
# lời gọi là đường dẫn /v1 cùng origin, y như lúc dev.
RUN pnpm build

FROM caddy:2.10-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /web/dist /srv
