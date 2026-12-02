# gitea-mcp

把 [Gitea MCP Server](https://gitea.com/gitea/gitea-mcp) 打包成懒猫微服 LPK，在微服上以 HTTP 传输方式常驻，供 MCP 客户端连接。

- 上游镜像：`docker.gitea.com/gitea-mcp-server:1.13.0`
- 微服镜像：`registry.lazycat.cloud/excitedeven/gitea-mcp-server:ba17aac58cf0c489`（用 `lzc-cli appstore copy-image` 从上游复制，微服只认官方源）
- 包名：`cloud.lazycat.app.gitea-mcp`（dev 覆盖为 `cloud.lazycat.app.gitea-mcp.dev`）

## 结构

```text
gitea-mcp/
  package.yml                                   # 静态元数据与权限
  lzc-manifest.yml                              # 服务、上游路由、环境变量模板
  lzc-deploy-params.yml                         # 部署参数（Gitea 地址 / 可选固定 token）
  lzc-build.yml / lzc-build.dev.yml             # 构建配置；build.sh 编状态页进 contentdir
  web/main.go                                   # 状态页（纯标准库，读环境变量 + 探活）
  resources/mcp-providers/gitea-mcp/mcp.yml     # 导出的 mcp-provider 资源
  icons/icon-badge.png                          # 图标备份
  lzc-icon.png
```

运行形态：

- `services.gitea-mcp` 跑上游镜像，靠 `MCP_MODE=http` 让镜像默认 CMD 走 HTTP 传输（监听 `:8080`，端点 `/mcp`、`/healthz`）。
- `application.routes` 把 `/` 转发到 `http://gitea-mcp:8080`；`public_path` 关掉 `/mcp`、`/healthz` 的微服登录态，鉴权交给 gitea-mcp 自己（Gitea token）。

## 导出给小龙猫的 Skill / MCP

装好后这个包会向微服投影两样东西：

- `resources/mcp-providers/gitea-mcp/mcp.yml` → `endpoint: /mcp`，小龙猫据此拼出 `http://app.cloud.lazycat.app.gitea-mcp.lzcx/mcp`
- `resources/skills/gitea-mcp/SKILL.md` → 告诉小龙猫什么场景该用 Gitea 工具、怎么带 `X-HC-USER-TICKET` 和 `Authorization`、哪些写操作要先确认

Skill 里不写任何令牌或微服私有地址，只引用包名和 `.lzcx` 规范入口。

## 状态页

打开应用根路径（`https://gitea-mcp.<微服名>.heiyu.space/`，走微服登录态）是一个只读状态页：

![状态页](docs/status-page.png)

- 运行状态：MCP 服务可达性/延迟、MCP 服务端版本（来自 `initialize` 的 `serverInfo.version`）、Gitea 连通性/延迟、Gitea 版本；卡底一行是最后检查时间与 `status.json` 链接，5 秒自动刷新
- 端点（只读）：MCP 端点 URL、传输方式、服务端口、健康检查路径
- 部署参数（可改）：Gitea 地址、固定 token 是否已设置、由 token 推导的鉴权方式，紧跟一行「应用详情 → 部署参数」的修改入口
- 客户端配置：现成的 `mcpServers` JSON，一键复制；没设固定 token 时连 `Authorization` 头一起给出，设了则只给 URL。下面折叠块是「怎么拿 Gitea 访问令牌」的分步说明（入口、scope 建议、令牌只显示一次）

页面不显示 token 本身，只显示「已设置 / 未设置」。`/mcp` 与 `/healthz` 仍然直连 gitea-mcp 服务，不受状态页影响。

## 部署

```bash
lzc-cli project deploy                        # 开发态，落到 .dev 包名
lzc-cli project release -o gitea-mcp.lpk       # 正式包
lzc-cli app install ./gitea-mcp.lpk            # 正式安装
```

镜像更新（换版本时）：

```bash
lzc-cli appstore copy-image docker.gitea.com/gitea-mcp-server:<tag> --arch amd64
# 输出形如 registry.lazycat.cloud/<账号>/gitea-mcp-server:<image_id>，替换 lzc-manifest.yml 里的 image
```

## 导出给小龙猫的 Skill / MCP

装好后这个包会向微服投影两样东西：

- `resources/mcp-providers/gitea-mcp/mcp.yml` → `endpoint: /mcp`，小龙猫据此拼出 `http://app.cloud.lazycat.app.gitea-mcp.lzcx/mcp`
- `resources/skills/gitea-mcp/SKILL.md` → 告诉小龙猫什么场景该用 Gitea 工具、怎么带 `X-HC-USER-TICKET` 和 `Authorization`、哪些写操作要先确认

Skill 里不写任何令牌或微服私有地址，只引用包名和 `.lzcx` 规范入口。

## 状态页

打开应用根路径（`https://gitea-mcp.<微服名>.heiyu.space/`，走微服登录态）是一个只读状态页：

![状态页](docs/status-page.png)

- 运行状态：MCP 服务可达性/延迟、MCP 服务端版本（来自 `initialize` 的 `serverInfo.version`）、Gitea 连通性/延迟、Gitea 版本；卡底一行是最后检查时间与 `status.json` 链接，5 秒自动刷新
- 端点（只读）：MCP 端点 URL、传输方式、服务端口、健康检查路径
- 部署参数（可改）：Gitea 地址、固定 token 是否已设置、由 token 推导的鉴权方式，紧跟一行「应用详情 → 部署参数」的修改入口
- 客户端配置：现成的 `mcpServers` JSON，一键复制；没设固定 token 时连 `Authorization` 头一起给出，设了则只给 URL。下面折叠块是「怎么拿 Gitea 访问令牌」的分步说明（入口、scope 建议、令牌只显示一次）

页面不显示 token 本身，只显示「已设置 / 未设置」。`/mcp` 与 `/healthz` 仍然直连 gitea-mcp 服务，不受状态页影响。

## 部署参数

| id | 类型 | 说明 |
| --- | --- | --- |
| `gitea_host` | string，可选 | gitea-mcp 连接的 Gitea。留空回退到 `https://gitea.<微服域名>` |
| `gitea_token` | secret，可选 | 固定 Access Token。留空时走凭据直通：每个客户端在自己请求里带 `Authorization: Bearer <Gitea token>` |

## 客户端接法

外部 MCP 客户端（HTTP 传输）：

```bash
claude mcp add --transport http gitea https://gitea-mcp.<微服名>.heiyu.space/mcp \
  --header "Authorization: Bearer <GITEA_TOKEN>"
```

微服内应用/agent：读 `/lzcapp/run/resources/mcp-providers/<包名>/gitea-mcp/mcp.yml` 拿到 `endpoint: /mcp`，再按应用间访问规则拼 `http://app.<包名>.lzcx/mcp`。这条路只在设置了 `gitea_token` 部署参数时可用——`.lzcx` 访问带的是 `X-HC-USER-TICKET`，gitea-mcp 不认这个头，需要服务端自带 token。

## 环境变量与密钥

容器内只有四个自建变量，够用就好：

| 变量 | 容器 | 用途 |
| --- | --- | --- |
| `MCP_TARGET` | app | 状态页探活用 |
| `GITEA_HOST` | app + 服务 | 显示的 Gitea 地址；也是 gitea-mcp 的实际上游 |
| `GITEA_TOKEN_SET` | app | 告诉页面 token 是否已设置，避免把 token 本身塞进 app 容器 |
| `MCP_MODE=http` | 服务 | gitea-mcp 走 HTTP 传输 |
| `GITEA_ACCESS_TOKEN` | 服务 | 可选的固定 token；填了会在应用详情的「环境变量」面板里明文可见 |

固定 token 走环境变量是懒猫的现状（部署参数只能渲染进 manifest），面板本身是管理员视图；不想在面板里露出来就别设固定 token，用凭据直通。

## 已知边界

- `public_path` 只关掉微服登录态，仍然要求处在该微服的客户端网络里；不是公网暴露。
- 不设 `gitea_token` 时，任何未带 token 的调用在需要鉴权的工具上会失败（`tools/list` 这类不需要 Gitea 的调用仍可用）。
- 复制镜像时只复制了 `amd64`；arm64 微服需要另跑一次 `--arch arm64` 并改 image。
