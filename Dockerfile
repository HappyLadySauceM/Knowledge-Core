FROM golang:1.26-alpine AS build
ARG HTTP_PROXY
ARG HTTPS_PROXY
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/knowledge-core ./cmd

FROM alpine:3.22
RUN addgroup -S -g 10001 knowledge-core && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core
COPY --from=build /out/knowledge-core /usr/local/bin/knowledge-core
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge-core"]
