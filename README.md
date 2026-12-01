# gitea-mcp

把 [Gitea MCP Server](https://gitea.com/gitea/gitea-mcp) 打包成懒猫微服 LPK，在微服上以 HTTP 传输方式常驻，供 MCP 客户端连接。

- 上游镜像：`docker.gitea.com/gitea-mcp-server:1.13.0`
- 微服镜像：`registry.lazycat.cloud/excitedeven/gitea-mcp-server:ba17aac58cf0c489`（用 `lzc-cli appstore copy-image` 从上游复制，微服只认官方源）
- 包名：`cloud.lazycat.app.gitea-mcp`（dev 覆盖为 `cloud.lazycat.app.gitea-mcp.dev`）

## 结构

```text
gitea-mcp/
  package.yml                                   # 静态元数据与权限
  lzc-manifest.yml                              # 服务、路由、环境变量模板
  lzc-deploy-params.yml                         # 部署参数（Gitea 地址 / 可选固定 token）
  lzc-build.yml / lzc-build.dev.yml             # 构建配置；image-only，无 contentdir
  resources/mcp-providers/gitea-mcp/mcp.yml     # 导出的 mcp-provider 资源
  lzc-icon.png
```

运行形态：

- `services.gitea-mcp` 跑上游镜像，靠 `MCP_MODE=http` 让镜像默认 CMD 走 HTTP 传输（监听 `:8080`，端点 `/mcp`、`/healthz`）。
- `application.routes` 把 `/` 转发到 `http://gitea-mcp:8080`；`public_path` 关掉 `/mcp`、`/healthz` 的微服登录态，鉴权交给 gitea-mcp 自己（Gitea token）。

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

## 已知边界

- `public_path` 只关掉微服登录态，仍然要求处在该微服的客户端网络里；不是公网暴露。
- 不设 `gitea_token` 时，任何未带 token 的调用在需要鉴权的工具上会失败（`tools/list` 这类不需要 Gitea 的调用仍可用）。
- 复制镜像时只复制了 `amd64`；arm64 微服需要另跑一次 `--arch arm64` 并改 image。
