FROM golang:1.26.1-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY pkg ./pkg
COPY api/swagger/docs ./api/swagger/docs

ARG APP_VERSION=dev
ARG APP_COMMIT=unknown
ARG APP_BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Version=${APP_VERSION} -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.Commit=${APP_COMMIT} -X github.com/HappyLadySauceM/Knowledge-Core/pkg/version.BuildDate=${APP_BUILD_DATE}" \
    -o /out/knowledge-core ./cmd

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 knowledge-core \
    && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core
COPY --from=builder /out/knowledge-core /usr/local/bin/knowledge-core
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge-core"]
