# Knowledge-Core · 1Panel v2 本地应用

适用于 Linux amd64、单实例和本地文件系统。内置 SQLite、内存缓存和本地媒体存储。服务器需能拉取 GHCR 镜像。安装包只包含应用模板，不能离线安装镜像。

## 安装

1. 从 [GitHub Releases](https://github.com/HappyLadySauceM/Knowledge-Core/releases) 下载正式版的 `knowledge-core-vX.Y.Z-1panel.tar.gz`。在 1Panel 文件管理中将其解压到目标节点的本地应用目录，默认是 `/opt/1panel/resource/apps/local/`。确认其下直接存在 `knowledge-core/data.yml` 和 `knowledge-core/X.Y.Z/docker-compose.yml`，版本号不带 v。自定义安装路径时替换 /opt。
2. 在应用商店同步本地应用，找到 Knowledge-Core 并安装。保留安装脚本执行权限，若面板提供生命周期脚本选项，请启用。使用 Docker 默认的 root 身份映射。不要勾选对外开放端口。
3. 将网站访问地址替换为自己的 HTTPS 源地址，例如 `https://blog.example.com`，不含路径或末尾斜杠。HTTP 端口默认 3000，可换成其他未占用的宿主机端口。该端口只用于反向代理。
4. 在 1Panel 网站中创建 HTTPS 反向代理。宿主机网络的代理指向 `http://127.0.0.1:3000`（按实际端口替换）；若代理容器也在 1panel-network，可使用 `http://实际容器名:3000`。保留原始 Host、Origin 和 HTTPS 协议信息。先限制访问，仅允许管理员连接。
5. 打开网站的 `/admin`。空库首次登录的用户名和密码均为 `KnowledgeCore`，改密后再对外开放。已有数据库沿用原凭据。

## 维护

- 应用实例目录中的 `data/` 保存 SQLite 和媒体，`configs/config.yaml` 为只读挂载，`backups/` 保存离线归档，`updates/` 保存程序及任务。后两者应预留完整归档和多个程序版本的空间。首次安装时脚本设置 data 和 backups 为 10001:10001、0700，updates 为 root:root、0755。启动器降权运行 API 和 Web。
- 在 Knowledge-Core 的「系统设置 → 系统更新」安装新版本。检查默认开启，安装需站主确认。升级时会短暂停机。迁移后验证失败可能需要人工恢复，详见[升级和恢复说明](https://github.com/HappyLadySauceM/Knowledge-Core/blob/main/docs/versioning.md)。
- 1Panel 显示基础镜像版本，实际应用版本以后台为准。更换基础镜像时先完成备份，同步新版模板并升级原实例，保留上述目录。不要与后台升级同时操作。重建容器仍使用已安装的程序。卸载应用前先把备份、配置和密钥保存到实例目录之外。
- 诊断时可在容器终端执行 `knowledge-core launcher --status`，或在宿主机检查 `http://127.0.0.1:3000/readyz`。服务维护期间就绪探针返回 503。

应用图标沿用项目的 Lucide BookOpen，授权说明随安装包提供。
