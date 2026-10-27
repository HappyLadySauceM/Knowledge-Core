# 运行态镜像：二进制由 CI 在 runner 内编译，这里只打包。
FROM alpine:3.22
RUN addgroup -S -g 10001 knowledge-core \
    && adduser -S -D -H -u 10001 -G knowledge-core knowledge-core
COPY --chmod=0755 bin/knowledge-core /usr/local/bin/knowledge-core
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/knowledge-core"]
