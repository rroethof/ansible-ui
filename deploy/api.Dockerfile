# --- build the SPA ----------------------------------------------------
FROM node:26-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# --- build the Go api with the SPA embedded ---------------------------
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY examples ./examples
# Replace the placeholder bundle with the real compiled SPA, then embed it.
RUN rm -rf internal/webui/dist
COPY --from=web /web/dist ./internal/webui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/api ./cmd/api

# --- runtime ----------------------------------------------------------
FROM alpine:3.25
LABEL org.opencontainers.image.source="https://github.com/rroethof/ansible-ui" \
      org.opencontainers.image.description="ansible-ui - API + embedded UI: a control plane for Ansible & IaC with a native live terminal"
RUN apk add --no-cache ca-certificates wget
RUN addgroup -g 10001 aui && adduser -D -u 10001 -G aui aui && mkdir -p /data && chown aui:aui /data
ENV HOME=/home/aui
COPY LICENSE /usr/share/doc/ansible-ui/LICENSE
COPY LICENSES/ /usr/share/doc/ansible-ui/LICENSES/
USER 10001:10001
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=3 \
  CMD ["wget", "--no-proxy", "-q", "-T", "3", "-O", "/dev/null", "http://127.0.0.1:8080/api/health"]
ENTRYPOINT ["/usr/local/bin/api"]
