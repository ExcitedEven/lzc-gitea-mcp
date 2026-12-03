---
name: gitea-mcp
description: 用户要求查看或操作微服上的 Gitea（仓库、文件、Issue、PR、分支、提交、标签、Actions、Wiki）时使用。工具来自 gitea-mcp 应用——它是 Gitea 的 MCP 入口，和 Gitea 本身是两个不同的应用。
---

# Gitea MCP

`cloud.lazycat.app.gitea-mcp` 是访问 Gitea 的 MCP 入口，**不是 Gitea 本身**。微服上的 Gitea 是另一个应用（`cloud.lazycat.app.gitea`），仓库、Issue、PR 这些数据都在它那里；gitea-mcp 只是把 Gitea 的 API 包成 MCP 工具。

所以：用户说「看我的仓库 / 提个 issue / 看这个 PR」，工具来自 gitea-mcp，数据仍然落在 Gitea 上；不要去找「gitea」应用的 MCP 工具，它没有，也不要因为装了 gitea 就以为 gitea-mcp 多余。

## 连接

服务端点是 `https://gitea-mcp.<微服域名>/mcp`（streamable HTTP，无状态）。怎么带凭据取决于客户端能不能自己设请求头，分两种情况。

### 走系统工具（小龙猫等平台转发）

工具名可能带 `mcp_hub_` 前缀，例如 `mcp_hub_gitea_mcp_get_me`，以当前可见的为准。这条路请求头由平台生成，调用方塞不进 `Authorization`，只能用部署参数里的固定 `gitea_token`。

- 返回 `token is required`：这次调用没带凭据，服务端也没配固定令牌。两种修法都要讲给用户，别只给固定令牌：用户自己的 MCP 客户端能设请求头时，就在那个客户端的配置里加 `Authorization: Bearer <令牌>`（见下一节）；客户端设不了请求头（小龙猫这条路就是），再请管理员在「详情 → 部署参数」里填 `gitea_token` 并保存。
- 返回 401 或 `invalid token`：令牌被 Gitea 拒绝，多半过期、拼错或 scope 不够（`read:user` 读用户、`read:repository` 读仓库）。同样先分清是客户端自带的令牌还是固定令牌，再让对应的人去换。

固定令牌的影响要跟用户讲清楚：经这条链路的所有操作都以同一个 Gitea 账号执行，操作记录也记在它名下；令牌来自管理员账号就等于把管理员权限给了每个使用者。需要各自身份时别走系统工具。

### 走自带请求头的 MCP 客户端或连接器

能配 headers 的客户端（Claude Code、Cursor、VSCode 之类），或者任何支持 http + 自定义头的 MCP 连接器，直接在客户端侧带本人的令牌：

```json
{
  "mcpServers": {
    "gitea": {
      "type": "http",
      "url": "https://gitea-mcp.<微服域名>/mcp",
      "headers": { "Authorization": "Bearer <本人的 Gitea 令牌>" }
    }
  }
}
```

gitea-mcp 应用状态页下半部分就是这段配置的现成副本，点「复制」粘过去即可。令牌由用户自己在 Gitea 的「设置 → 应用 → 生成令牌」里生成，只读场景给 `read:repository`、`read:user`；存哪儿（客户端配置、环境变量、凭据管理器）由用户自己决定。这样每个客户端用的是各自账号，权限和留痕都分得开。

即使管理员配了固定令牌，客户端自带 `Authorization` 时仍以客户端带来的为准——固定令牌只是没带凭据时的兜底。

令牌和票据只在用户自己的环境里配置：不要让用户把它们发到对话里，也不要由助手代填、代存或写进任何文件。

## 使用

先定位再动手，读为主：

- 找仓库用 `search_repos`；读仓库信息、分支保护用 `repo_read`。
- 看文件用 `get_file_contents`，目录用 `get_dir_contents`，整棵树用 `get_repository_tree`。
- Issue 用 `list_issues` / `issue_read`；PR 用 `list_pull_requests` / `pull_request_read`，看 diff、文件、提交状态也走 `pull_request_read` 的 `method`。
- 提交、分支、标签、Actions、Wiki 分别对应 `commit_read`、`branch_read`、`tag_read`、`actions_run_read`、`wiki_read`。
- 结果多时先用 `per_page` 与 `page` 收窄，再向用户摘要；不要整段回显原始 JSON。

写操作（建/改 Issue 与评论、创建或更新文件、建 PR、合并、建删分支标签、触发 Actions）必须先确认目标仓库、分支和影响范围；用户已明确指定且意图清楚时才直接执行。

失败时报告工具返回的实际错误文本（`isError` 内容），不要猜测成功，也不要重试成不同参数掩盖问题。

## 边界

- 只做代码协作相关操作。不改 Gitea 站点设置，不创建、删除或转述访问令牌，不碰其他用户的数据。
- Actions 的 secrets 与变量只报名称或“已设置”，不回显值。
- 批量或不可逆操作（删除分支/标签、合并 PR、关闭 Issue）执行前列出将受影响的对象，得到确认再动手。
