# 通知运行与密钥轮换

## SMTP 配置

身份功能启用时，通知配置必须包含 SMTP 主机、端口、发件人和 32 字节 Base64 邮件载荷密钥。默认要求同时配置 SMTP 用户名与密码，密钥和凭据应通过部署平台的秘密管理注入。

仅当 SMTP 服务位于受信任网络并明确允许来源实例免认证中继时，才设置 `notification.smtp-allow-unauthenticated: true`。这种模式必须保持用户名和密码为空；应用仍强制 STARTTLS 和 TLS 证书校验。

## Worker 与 Prometheus 指标

通知 worker 默认并发数为 4、发件箱轮询间隔为 1 秒、单次 SMTP 超时为 10 秒。可分别使用 `notification.worker-count`、`notification.poll-interval` 和 `notification.send-timeout` 调整；有效范围为 1–32 个 worker、100 毫秒–30 秒轮询和 1–60 秒超时，修改后需重启。

通知观察端口保留业务指标语义，由装配层转换为公共 OpenTelemetry 指标，经 OTLP HTTP/protobuf 推送至既有 Collector，再由 Collector 转换并写入 Prometheus。应用不提供 `/metrics` 监听器。启用配置、名称映射和 Grafana 关联见[可观测性接入](observability.md)。

主要指标包括 `knowledge_core_notification_outbox_messages{state="pending|sending|failed"}`、`knowledge_core_notification_outbox_oldest_pending_age_seconds`、`knowledge_core_notification_delivery_attempts_total{outcome="success|failure"}`、`knowledge_core_notification_terminal_failures_total` 和 `knowledge_core_notification_outbox_stats_last_success_timestamp_seconds`。数据库快照每 30 秒刷新；快照失败次数通过 `knowledge_core_notification_outbox_stats_refresh_failures_total` 统计。

以下规则可作为部署告警的起点，再按实际 SLA 调整：

```yaml
groups:
  - name: knowledge-core-notification
    rules:
      - alert: NotificationOutboxBacklog
        expr: knowledge_core_notification_outbox_oldest_pending_age_seconds > 300
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: Notification outbox has an overdue pending message
      - alert: NotificationDeliveryTerminalFailure
        expr: increase(knowledge_core_notification_terminal_failures_total[5m]) > 0
        labels:
          severity: warning
        annotations:
          summary: A notification delivery reached a terminal failure state
      - alert: NotificationOutboxStatsStale
        expr: time() - knowledge_core_notification_outbox_stats_last_success_timestamp_seconds > 90
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: Notification outbox metrics have not refreshed recently
```

## 邮件载荷密钥轮换

发件箱中的正文使用 AES-256-GCM 加密。当前运行时只装载一个密钥，因此仍有待发送或正在发送的密文时，不能直接替换密钥，否则 worker 无法解密这些邮件。

1. 通过部署入口暂时停止新的注册验证、密码重置和组织邀请邮件入队；保持现有 worker 运行以排空队列。
2. 确认 `email_outbox` 中 `pending` 和 `sending` 状态的记录均为零，且发送任务已完成或终止并清除了密文。
3. 对所有实例执行优雅停机，确认没有旧版本实例仍在处理邮件。
4. 生成新的随机 32 字节密钥，并在密钥管理平台更新所有实例使用的同一配置值；不要通过命令行参数或日志传递密钥。
5. 重新启动实例，验证通知配置通过启动检查，并执行一次受控的邮件投递。
6. 恢复邮件入队功能，并在部署记录中注明轮换完成时间与密钥版本标识；记录中不得包含密钥值。

如果队列无法排空，暂缓轮换并保留旧密钥。不要删除仍可解密待处理载荷的密钥，也不要手工清空队列来绕过轮换检查。轮换期间必须避免新旧密钥配置的实例同时处理同一发件箱。

## 邮件链接与日志

验证、重置和邀请落地页应返回 `Referrer-Policy: no-referrer`，避免加载第三方资源，并在处理令牌后将浏览器导航到不含令牌的地址。反向代理、CDN、分析脚本和错误追踪配置不得记录邮件链接中的查询参数、请求正文、Cookie 或 `Authorization` 请求头。

通知 worker 的日志包含任务 ID、状态、错误类型及 request/trace/span/source_trace 关联标识；每次尝试使用独立 trace，以 Span Link 关联入队来源。排查具体收件问题时，应通过受控邮件系统和任务状态进行，不得把令牌、正文、收件地址或 SMTP 凭据复制到日志中。
