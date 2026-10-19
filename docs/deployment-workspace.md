# 工作区部署与运维

## 拓扑与首次启动

交付物为固定版本 Go 二进制与 `web/.next/standalone`，不是前端开发服务器。按 `go.mod` 使用项目 Go 版本；前端使用 Node.js 24 LTS、pnpm 10.22 与已提交锁文件：

```sh
just api
just verify
cd web
pnpm install --frozen-lockfile
pnpm build
HOSTNAME=127.0.0.1 PORT=3000 node .next/standalone/server.js
```

必须运行 `pnpm build`（包含静态文件打包），不能只运行 `next build` 后复制不完整 standalone。部署时交付整个 standalone，包含 `.next/static` 与 `public`。构建不需要真实厂商密钥。

1. 从 `configs/config-example.yaml` 建立部署配置，文件与持久目录仅服务账号/运维可访问；运行 `knowledge-core --config /etc/knowledge/config.yaml`。
2. Go 仅监听内部 `127.0.0.1:8081`，Next 仅监听 `127.0.0.1:3000`。容器部署改为明确内部服务地址，不把管理 API、数据库、Redis 或对象存储直接暴露公网。
3. `identity.enabled: true`、`identity.cookie-secure: true`，`identity.web-base-url: https://knowledge.example.com`。Next 设置 `KNOWLEDGE_CORE_WEB_ORIGIN=https://knowledge.example.com`、`KNOWLEDGE_CORE_API_ORIGIN=http://127.0.0.1:8081`；API_ORIGIN 只含可信内部 origin，不带用户输入路径/凭据。
4. 反向代理只信任实际边界代理地址；本机代理可设 `server.trusted-proxies: [127.0.0.1/32]`，不得设为所有地址。代理覆写 Host/forwarded headers；不开放通配 CORS。生产浏览器只使用同一个 HTTPS origin，Secure/HttpOnly/SameSite 与 CSRF 不降级。
5. 首次访问 `/login`，仅未初始化站点提供真实所有者初始化。使用受控邮箱、强密码并保护入口；初始化后不再创建第二位初始所有者。不用示例身份或生产 DemoStore。
6. 本机检查 `/livez`、`/readyz`；初始化/登录、文档草稿与公开快照、附件上传/Range、组织权限、站点素材分别验证后再开放流量。readiness 应检查实际配置的存储，不用静态成功页面替代。

### Nginx 同源 HTTPS 示例

替换域名/证书；这是单机示例而非已替你部署的生产服务。长上传只对真正 raw-byte 路由单独放宽，普通 JSON 仍有 Go 端 1 MiB/15 秒限制。

```nginx
server {
    listen 443 ssl;
    server_name knowledge.example.com;
    ssl_certificate /protected/tls/fullchain.pem;
    ssl_certificate_key /protected/tls/privkey.pem;
    client_max_body_size 1m;

    location ~ ^/api/v1/organizations/[^/]+/uploads/[^/]+/bytes$ {
        client_max_body_size 20m;
        client_body_timeout 130s;
        proxy_request_buffering off;
        proxy_read_timeout 130s;
        proxy_send_timeout 130s;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_pass http://127.0.0.1:8081;
    }
    location /api/v1/ {
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_pass http://127.0.0.1:8081;
    }
    location / {
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_pass http://127.0.0.1:3000;
    }
}
```

另外把 HTTP 重定向至同一 HTTPS origin；健康探针从内部访问 Go，不把所有内部路由转发公网。若部署上调上传额度，必须同步代理与受控 media 配置，不能全局放宽 JSON。

## 数据与临时状态

- SQLite 默认本地文件持久化，必须持久卷，迁移校验历史脚本 SHA；不使用 NFS 多主共享数据库。服务从开库到关闭持有维护共享锁，完整备份需停全部副本。启动迁移失败不可忽略。
- PostgreSQL 按现有独立迁移 CLI 的部署流程运行对应数据库迁移，先做测试环境演练；不把 SQLite 命令套到 PG。凭据通过受保护配置/环境注入，校验连接 TLS 与最小权限。
- `cache.driver: memory` 的短期状态随进程丢失，单机容量默认 10000；多副本若要共享限流/OAuth 流程状态，应配置独立 Redis。账号、会话摘要与业务数据仍在数据库，Redis 不是完整业务备份。
- 本地附件使用 `media.local-root` 的独立持久卷。S3 必须私有专用桶，注入 endpoint/bucket/region/secure 与 access/secret 环境变量，应用启动拒绝公开桶策略；不经浏览器公开桶 URL。不要让生命周期规则提前删掉应用代次。默认 20 MiB/文件、30 个/批、100 MiB/批和组织总额、1 MiB UTF-8 文本编辑，失败暂存/退休字节在清扫前继续计账。详见 [附件](media-storage.md)。

## 模型、密钥与通知

模型密钥用专用、随机 32 字节 Base64 `KNOWLEDGE_CORE_AGENT_MASTER_KEY`；不得复用通知 payload 加密密钥。主密钥缺省时文档服务仍可运行，模型执行明确不可用，不做合成成功。站点管理员配置真实连接/模型/Agent，接口不回密钥。端点默认 HTTPS 公网，确需本地服务时用 `KNOWLEDGE_CORE_AGENT_ALLOWED_ENDPOINTS` 精确放行基地址；元数据地址等仍不可用，不启用任意代理/重定向。

三协议使用固定 Eino 适配版本，含已记录的 Claude 流式 race 补丁；真实厂商认证、限额和具体模型工具能力必须在你的端点联调，受控 HTTP 测试不等于厂商验收。配置版本固定在每次执行，停用会阻断在途提交，密钥轮换不偷偷替换旧执行快照。详见 [模型](agent-models.md)。

邀请投递需实际 SMTP、STARTTLS 与专用通知保护密钥；未配置时明确不可用。密钥经独立保护渠道备份，不进入普通数据归档，参见 [通知运维](notification-operations.md)、[备份恢复](backup-restore.md)。

## 运行、取消与提炼

- 执行默认共享并发 2、准入总量 20、租约 30 秒、单次预算 5 分钟；任务、群回复、提炼共用持久队列，不依赖浏览器存活。所有副本使用同一正确数据库与统一配置，不能靠提高容量掩盖拥塞。
- 检查每次 run 的状态、固定快照、已提交操作和保留产物；取消可能已经提交部分操作，fence 阻止迟到 worker 再写，但不是撤销业务。重试是明确的新 run，不自动整轮重放；失败附件/文本可按当前权限读取，生成附件须明确导入。
- 崩溃后过期运行按记录失败，不重复提交。停止 API 接入新请求，给 HTTP shutdown 与 worker 有界停止留时间，强杀后先查看记录，不清库/删操作记录“解锁”。停用 Agent、原人类撤权或来源撤权都会阻断后续执行/提交。
- 计划使用 Asia/Shanghai，一次/日/周不追赶全部错过时点，也不重叠启动；暂停/恢复是服务端持久状态。系统时间需同步，恢复后人工核对下一触发时点。
- 站点统一选择提炼 Agent；各群所有者显式开启安静窗口，保存授权人。后台每 30 秒扫描，10 分钟无人类消息才达 quiet 条件；Agent 回复不重置窗口。游标有限窗口持久去重，手工入口不绕过授权。原授权人离群/资源撤权会失败封闭。
- 默认全部人工审核。自动模式仅接受服务端可证明的首条原话和明确领域策略，其余保留候选；不会自动发布或自动给所有 Agent 授权 Skill。Skill/知识版本固定后，使用前仍复核当前来源、停用及授权。详见 [知识](knowledge-workspace.md)、[群聊](collaboration.md)、[任务](execution-tasks.md)。

## 验证、升级与故障处置

每次交付执行 `just api` → `just verify`；并发包 race，前端 lint/typecheck/单测/`pnpm build`/真实 HTTPS Playwright。生产页使用真实后端空态，导航未保存保护与无障碍弹窗保留，演示状态不进入 Provider 图。

上线前按 [完整备份恢复](backup-restore.md) 保存一致数据、实际字节、独立密钥、旧镜像及配置，在空环境验证后升级。失败时保持入口关闭，在新空环境恢复旧版本完整归档后切换，不回滚已升级 schema 的二进制。模型供应商/SMTP/公网证书、部署实际 PG/S3 灾备工具须分别记录通过/跳过/阻塞；不得把本地受控验收标为所有外部环境已验证。
