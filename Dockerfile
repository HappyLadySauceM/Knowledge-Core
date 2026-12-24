ARG BASE_IMAGE=zot.infra-registry.svc.cluster.local:5000/infrastructure/node:24-alpine
FROM ${BASE_IMAGE}
WORKDIR /var/lib/knowledge-core
COPY bin/.seed/ /opt/knowledge-core/seed/
RUN chmod 0755 /opt/knowledge-core/seed/api/knowledge-core \
    && addgroup -S -g 10001 knowledge-core \
    && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core \
    && ln -s /opt/knowledge-core/seed/api/knowledge-core /usr/local/bin/knowledge-core \
    && ln -s /opt/knowledge-core/seed/api/knowledge-core /opt/knowledge-core/launcher \
    && mkdir -p data backups cache /etc/knowledge-core \
    && ln -s /var/lib/knowledge-core/cache /opt/knowledge-core/seed/web/.next/cache \
    && chown 10001:10001 data backups cache
USER 10001:10001
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=6s --start-period=30s --retries=6 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/readyz || exit 1
ENTRYPOINT ["/opt/knowledge-core/launcher"]
CMD ["launcher"]
