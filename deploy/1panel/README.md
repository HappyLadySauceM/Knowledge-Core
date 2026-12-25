# Knowledge-Core · 1Panel v2 本地应用

适用于 Linux amd64、单实例和本地文件系统。内置 SQLite、内存缓存和本地媒体存储。服务器需能拉取 GHCR 镜像。安装包只包含应用模板，不能离线安装镜像。

## 安装

1. 从 [GitHub Releases](https://github.com/HappyLadySauceM/Knowledge-Core/releases) 下载正式版的 `knowledge-core-vX.Y.Z-1panel.tar.gz`。在 1Panel 文件管理中将其解压到目标节点的本地应用目录，默认是 `/opt/1panel/resource/apps/local/`。确认其下直接存在 `knowledge-core/data.yml` 和 `knowledge-core/X.Y.Z/docker-compose.yml`，版本号不带 v。自定义安装路径时替换 /opt。
2. 在应用商店同步本地应用，找到 Knowledge-Core 并安装。保留安装脚本执行权限，若面板提供生命周期脚本选项，请启用。使用 Docker 默认的 root 身份映射。不要勾选对外开放端口。
3. 将网站访问地址替换为自己的 HTTPS 源地址，例如 `https://blog.example.com`，不含路径或末尾斜杠。HTTP 端口默认 3000，可换成其他未占用的宿主机端口。该端口只用于反向代理。
4. 在 1Panel 网站中创建 HTTPS 反向代理。宿主机网络的代理指向 `http://127.0.0.1:3000`（按实际端口替换）；若代理容器也在 1panel-network，可使用 `http://实际容器名:3000`。保留原始 Host、Origin 和 HTTPS 协议信息。先限制访问，仅允许管理员连接。
5. 打开网站的 `/admin`。空库首次登录的用户名和密码均为 `KnowledgeCore`，改密后再对外开放。已有数据库沿用原凭据。

## 在 1Panel 配置定时同步

计划任务定期下载并校验模板。你仍然决定何时导入面板、备份和升级。全程可以关闭 1Panel API。若只想手动下载，按安装第 1 步将新版合并到原目录，保留旧版本子目录。

### 准备脚本

目标节点需有 Python 3.9+、GNU timeout，并能访问 GitHub。使用 1Panel 文件管理，在解压后的 `knowledge-core/` 目录找到 `sync.py`，将它复制为 `/usr/local/sbin/knowledge-core-sync.py`，仅允许 root 写入。旧版安装包（例如 v2.3.0）没有附带脚本，可从[项目源码](https://github.com/HappyLadySauceM/Knowledge-Core/blob/main/deploy/1panel/sync.py)获取。已有该文件的用户可直接创建任务。脚本不会自动更新自身。

### 创建计划任务

在部署博客的节点打开 **计划任务 → 创建计划任务**，按下表填写。

| 配置项 | 建议值 |
| --- | --- |
| 任务类型 | Shell 脚本 |
| 任务名称 | Knowledge-Core 同步应用模板 |
| 执行周期 | 每 6 小时一次 |
| 执行位置 | 安装 1Panel 的宿主机 |

将以下命令粘贴到脚本内容中。自定义安装路径时将 `/opt/1panel` 改为节点实际的 1Panel 根目录。

```bash
/usr/bin/timeout 180 /usr/bin/python3 -I /usr/local/sbin/knowledge-core-sync.py --panel /opt/1panel
```

保存后先点「执行一次」，在执行记录中确认出现 `knowledge-core vX.Y.Z verified`。超时退出码为 124，请检查节点到 GitHub 的网络。脚本校验正式版附件 SHA256、文件清单和镜像标签，只接收 2.x 稳定版。新主版本需先确认迁移兼容性。

任务成功后，进入 **应用商店 → 全部 → 本地 → 同步本地应用**。完成导入后再查看「可升级」。计划任务不会操作容器或重启站点。

## 升级原实例

1. 在「应用商店 → 全部 → 本地」点击「同步本地应用」，等待任务完成。此操作会重新扫描节点上的本地应用。进入「可升级」查找 Knowledge-Core。若未出现，检查版本目录、忽略升级列表和同步日志。仅刷新「已安装」不会导入模板。
2. 先备份原实例，将配置、密钥和完整数据另存到实例目录之外。核对目标镜像、端口、环境变量及四个持久化目录。升级会短暂停机，请在低峰期操作并暂停博客后台更新。
3. 点击「升级」，选择目标正式版，启用备份和拉取镜像。保留原实例名和挂载。面板显示的是镜像模板版本，博客后台显示实际运行版本。
4. 等待容器就绪，按实际端口验证以下两个接口。确认版本后再检查文章、附件、登录和真实来源 IP。

```bash
curl -fsS http://127.0.0.1:3000/readyz
curl -fsS http://127.0.0.1:3000/api/v1/version
```

**旧版过渡** 已发布的 v2.3.0 启动器会继续使用 `updates/current.json` 指向的程序。1.x 实例先在博客后台完成应用升级，再同步匹配的镜像模板。同步脚本仅在默认实例的运行版本已是 v2.3.0 时为旧模板开启跨主版本升级。自定义实例名需按实际路径核对运行版本并调整脚本。

**新版行为** 配套模板通过 `KNOWLEDGE_CORE_PANEL_IMAGE` 指定版本。启动器优先处理未完成的恢复任务。只有镜像内的稳定版更新时才会在启动阶段检查迁移历史、备份、预检和验证候选程序。已安装程序更新或同版本时继续使用它。若准备失败或已回退，请检查任务记录和日志，重启不会反复尝试同一次失败的切换。

**恢复** 如果就绪检查持续失败，请保留日志和 `updates/current.json`，检查 `knowledge-core launcher --status`。迁移后无法安全回退时，先停止实例，再从升级前同一时间点的完整备份恢复数据库、媒体、配置、密钥和版本目录。单独降级镜像无法恢复旧数据库。

## 维护

- 应用实例目录中的 `data/` 保存 SQLite 和媒体，`configs/config.yaml` 为只读挂载，`backups/` 保存离线归档，`updates/` 保存程序及任务。后两者应预留完整归档和多个程序版本的空间。首次安装时脚本设置 data 和 backups 为 10001:10001、0700，updates 为 root:root、0755。启动器降权运行 API 和 Web。
- 在 Knowledge-Core 的「系统设置 → 系统更新」安装新版本。检查默认开启，安装需站主确认。升级时会短暂停机。迁移后验证失败可能需要人工恢复，详见[升级和恢复说明](https://github.com/HappyLadySauceM/Knowledge-Core/blob/main/docs/versioning.md)。
- 1Panel 显示基础镜像版本，实际应用版本以后台为准。更换基础镜像时先完成备份，同步新版模板并升级原实例，保留上述目录。不要与后台升级同时操作。重建容器仍使用已安装的程序。卸载应用前先把备份、配置和密钥保存到实例目录之外。
- 诊断时可在容器终端执行 `knowledge-core launcher --status`，或在宿主机检查 `http://127.0.0.1:3000/readyz`。服务维护期间就绪探针返回 503。

应用图标沿用项目的 Lucide BookOpen，授权说明随安装包提供。
