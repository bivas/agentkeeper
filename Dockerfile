FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/client-auditor ./cmd/client-auditor && \
    go build -ldflags="-s -w" -o /bin/client-admin ./cmd/client-admin && \
    go build -ldflags="-s -w" -o /bin/session-manager ./cmd/session-manager && \
    go build -ldflags="-s -w" -o /bin/secret-broker ./cmd/secret-broker && \
    go build -ldflags="-s -w" -o /bin/secret-seeder ./cmd/secret-seeder && \
    go build -ldflags="-s -w" -o /bin/dashboard-api ./cmd/dashboard-api

FROM alpine:3.23 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S agentkeeper && adduser -S agentkeeper -G agentkeeper

RUN mkdir -p /var/lib/agentkeeper/audit \
    && chown -R agentkeeper:agentkeeper /var/lib/agentkeeper

USER agentkeeper

# client-auditor image
FROM runtime AS client-auditor
COPY --from=builder /bin/client-auditor /usr/local/bin/client-auditor
EXPOSE 8088
ENTRYPOINT ["client-auditor"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]

# client-admin image
FROM runtime AS client-admin
COPY --from=builder /bin/client-admin /usr/local/bin/client-admin
EXPOSE 8081
ENTRYPOINT ["client-admin"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]

# session-manager image
FROM runtime AS session-manager
COPY --from=builder /bin/session-manager /usr/local/bin/session-manager
EXPOSE 8082
ENTRYPOINT ["session-manager"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]

# secret-broker image
FROM runtime AS secret-broker
RUN mkdir -p /var/lib/agentkeeper/secrets \
    && chown -R agentkeeper:agentkeeper /var/lib/agentkeeper/secrets
COPY --from=builder /bin/secret-broker /usr/local/bin/secret-broker
EXPOSE 8080
ENTRYPOINT ["secret-broker"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]

# secret-seeder image (Kubernetes Job — runs to completion, no exposed port)
FROM runtime AS secret-seeder
COPY --from=builder /bin/secret-seeder /usr/local/bin/secret-seeder
ENTRYPOINT ["secret-seeder"]

# dashboard-api image (operator dashboard BFF)
FROM runtime AS dashboard-api
COPY --from=builder /bin/dashboard-api /usr/local/bin/dashboard-api
EXPOSE 8084
ENTRYPOINT ["dashboard-api"]
CMD ["--config", "/etc/agentkeeper/config.yaml"]
