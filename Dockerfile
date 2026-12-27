FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/chat.php.spb ./cmd/chat.php.spb

FROM alpine:3.21
LABEL com.chatphpspb.managed="true" \
      com.chatphpspb.installer="true"
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 -S chatphpspb \
    && adduser -S -D -H -u 10001 -G chatphpspb chatphpspb \
    && mkdir -p /etc/chat.php.spb /data \
    && chown chatphpspb:chatphpspb /data
WORKDIR /data
COPY --from=build /out/chat.php.spb /usr/local/bin/chat.php.spb
VOLUME /data
EXPOSE 8080
USER chatphpspb
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/chat.php.spb"]
CMD ["-config", "/etc/chat.php.spb/config.toml"]
