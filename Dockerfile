FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/spchat ./cmd/spchat

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S spchat \
    && adduser -S -D -H -G spchat spchat
WORKDIR /data
COPY --from=build /out/spchat /usr/local/bin/spchat
VOLUME /data
EXPOSE 8080
USER spchat
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/spchat"]
CMD ["-config", "/etc/spchat/config.toml"]
