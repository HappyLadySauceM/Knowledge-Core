# 运行态镜像：二进制由 CI 在 runner 内编译，这里只打包。
# 默认走集群内 Zot；本地可 --build-arg BASE_IMAGE=alpine:3.22 覆盖。
ARG BASE_IMAGE=zot.infra-registry.svc.cluster.local:5000/infrastructure/alpine:3.22
FROM ${BASE_IMAGE}
RUN addgroup -S -g 10001 knowledge-core \
    && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core
COPY --chmod=0755 bin/knowledge-core /usr/local/bin/knowledge-core
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge-core"]
