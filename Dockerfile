FROM node:24.22.1-alpine3.24 AS web
WORKDIR /usr/src/paisa
COPY package.json package-lock.json* ./
RUN npm install -g npm@12.2.1 \
    && npm --version \
    && npm ci
COPY . .
RUN npm run build

FROM golang:1.26.11-alpine3.24 AS go
WORKDIR /usr/src/paisa
RUN apk --no-cache add sqlite gcc g++
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
COPY --from=web /usr/src/paisa/web/static ./web/static
RUN VERSION="$(cat VERSION)" && \
    CGO_ENABLED=1 go build -ldflags "-X github.com/ananthakumaran/paisa/internal/version.current=${VERSION}"

FROM alpine:3.24.3
# Run as an unprivileged user by default. The data directory and the user's
# cache (for the rotating log file) are writable, the binary is not.
RUN apk --no-cache add ca-certificates ledger tzdata \
    && addgroup -g 10001 paisa \
    && adduser -D -u 10001 -G paisa -h /home/paisa paisa \
    && mkdir -p /data/paisa \
    && chown 10001:10001 /data/paisa
ENV HOME=/home/paisa \
    XDG_DOCUMENTS_DIR=/data
WORKDIR /app
COPY --from=go /usr/src/paisa/paisa /usr/bin/
USER 10001:10001
EXPOSE 7500
CMD ["paisa", "serve", "--host", "0.0.0.0"]
