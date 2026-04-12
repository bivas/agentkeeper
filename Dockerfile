FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/client-auditor ./cmd/client-auditor

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S auditor && adduser -S auditor -G auditor

COPY --from=builder /bin/client-auditor /usr/local/bin/client-auditor

RUN mkdir -p /var/lib/agentkeeper/audit \
    && chown -R auditor:auditor /var/lib/agentkeeper

USER auditor

EXPOSE 8080

ENTRYPOINT ["client-auditor"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]
