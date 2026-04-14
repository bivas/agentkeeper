FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/client-auditor ./cmd/client-auditor && \
    go build -ldflags="-s -w" -o /bin/client-admin ./cmd/client-admin && \
    go build -ldflags="-s -w" -o /bin/session-manager ./cmd/session-manager

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S agentkeeper && adduser -S agentkeeper -G agentkeeper

COPY --from=builder /bin/client-auditor /usr/local/bin/client-auditor
COPY --from=builder /bin/client-admin /usr/local/bin/client-admin
COPY --from=builder /bin/session-manager /usr/local/bin/session-manager

RUN mkdir -p /var/lib/agentkeeper/audit \
    && chown -R agentkeeper:agentkeeper /var/lib/agentkeeper

USER agentkeeper

EXPOSE 8080 8081 8082
