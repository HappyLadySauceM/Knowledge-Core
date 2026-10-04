FROM alpine:3.22
ARG APP_VERSION=unknown
LABEL org.opencontainers.image.version="${APP_VERSION}"

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 knowledge-core \
    && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core
COPY bin/knowledge-core /usr/local/bin/knowledge-core
RUN chmod 0555 /usr/local/bin/knowledge-core
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge-core"]
