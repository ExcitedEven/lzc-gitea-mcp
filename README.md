# Gitea MCP 服务器

[English](README.en.md) · 简体中文

[![](https://img.shields.io/badge/powered_by-dsh-4D6BFE?style=flat-square&logo=deepseek&logoColor=white)](https://github.com/deepseek-ai/deepseek-harness)

把懒猫微服上的 Gitea 接成 MCP 服务：仓库、文件、Issue、PR、分支、提交、标签、Actions、Wiki 都能在支持 MCP 的 AI 客户端里直接操作。

> 注意 `gitea-mcp` 是 Gitea 的 MCP 入口，**和 Gitea 是两个应用**。数据都存在 Gitea（`cloud.lazycat.app.gitea`）里，这个应用只把 Gitea 的 API 包成 MCP 工具；想通过 AI 操作 Gitea，装这个应用就够了，不用去 Gitea 里找 MCP。

## 装好之后

打开应用根路径就是状态页，能直接看服务和 Gitea 通不通：

![状态页](docs/status-page.png)

页面下半部分是现成的客户端配置，点「复制」粘到任意支持 HTTP 传输的 MCP 客户端里即可；下面还有个折叠块讲怎么拿 Gitea 访问令牌。

`/mcp` 是 MCP 端点，`/healthz` 是健康检查，两者都在登录态保护之外（由 Gitea 令牌自己鉴权），状态页本身需要微服登录。

## 用起来

**自己带令牌的客户端**（Claude Code 等）：

```bash
claude mcp add --transport http gitea https://gitea-mcp.<微服名>.heiyu.space/mcp \
  --header "Authorization: Bearer <你的 Gitea 令牌>"
```

**小龙猫**（微服内置的 AI 助手）：直接说“看看我 Gitea 上的仓库 / 给我提个 issue”就行，走系统工具调用，不用自己配地址。这条路请求头由平台生成，带不了个人令牌，所以需要管理员在部署参数里配一个固定 `gitea_token`；配好后所有使用者共用这一个 Gitea 身份。

**令牌**：在 Gitea 的「设置 → 应用 → 生成令牌」里创建。只读就选 `read:repository`、`read:user`，要建 issue、推分支再加对应的 `write:*`。令牌只显示一次，存在你自己的客户端配置里，别发到对话或写进脚本。

## 配置

只有两个部署参数，在「应用详情 → 部署参数」里改：

| 参数 | 说明 |
| --- | --- |
| `gitea_host` | 要连接的 Gitea 地址，留空指向本微服的 `https://gitea.<微服域名>` |
| `gitea_token` | 可选的固定令牌。留空时每个客户端必须自己带 `Authorization`；填了则作为兜底凭据 |

改完保存，应用会自动重新配置并重启。

## 遇到问题

| 现象 | 原因与处理 |
| --- | --- |
| 工具调用报 `token is required` | 服务端没配固定令牌，这次请求也没带 `Authorization`。要么客户端自己加头，要么管理员配 `gitea_token` |
| 返回 401 / `invalid token` | 令牌被 Gitea 拒绝：过期、拼错，或 scope 不够（读用户信息要 `read:user`） |
| 状态页「固定 token 未设置」 | 与上面两条同源，页面会如实反映 |
| 打开页面跳登录 | 正常，状态页在微服登录态后面；MCP 端点不需要 |

## 边界

- MCP 端点只关掉了微服登录态，仍然需要处在微服客户端网络里，不是公网暴露。
- 固定令牌会让所有调用共用一个 Gitea 身份；用管理员令牌等于把管理员权限给了每个使用者。需要各自身份就让客户端各自带令牌。
- 镜像只复制了 amd64，arm64 微服需要另行处理。

## 开发

构建、部署、镜像复制、资源投影这些开发者信息在 [AGENTS.md](AGENTS.md)。

## 许可

本仓库是 [gitea-mcp](https://gitea.com/gitea/gitea-mcp)（MIT）的微服打包与状态页，同样以 MIT 授权，见 [LICENSE](LICENSE)。
