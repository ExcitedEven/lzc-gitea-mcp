# gitea-mcp

把 `docker.gitea.com/gitea-mcp-server` 包成微服应用 `cloud.lazycat.app.gitea-mcp`，以 HTTP 传输跑 MCP 服务，另带一个只读状态页。

## 构建与部署

```bash
lzc-cli project lint
lzc-cli project deploy                # 开发态，落到 .dev 包名
lzc-cli project release -o gitea-mcp.lpk
lzc-cli app install ./gitea-mcp.lpk   # 同版本号重装也接受
```

`project deploy/info/exec` 走 debug bridge 调 ssh，沙箱回落到 workspace-write 时会因 `/etc/ssh/ssh_config.d/*.conf` 权限被拒，需要放宽。`project exec` 只进得了 app 容器；业务镜像是 distroless（没有 `sh`、`mkdir`），排查一律用 `lzc-cli docker inspect/logs/ps`。

版本号用 `<上游版本>+<重打包序号>`（如 `1.13.0+1`），上游升级换基座；懒猫只比较版本字符串、不按 semver 排序，只有上架商店才要求合法 semver。具体数字发布前再定。

## 结构

```text
package.yml / lzc-manifest.yml / lzc-deploy-params.yml   元数据、运行结构、部署参数
lzc-build.yml / lzc-build.dev.yml                       构建配置（build.sh → dist/ 进 contentdir）
web/main.go                                             状态页
resources/mcp-providers/gitea-mcp/mcp.yml               导出的 mcp-provider
resources/skills/gitea-mcp/SKILL.md                      导出给小龙猫的 skill
```

## 镜像

微服到不了 `docker.gitea.com`，必须先复制到官方源，manifest 里写复制后的地址：

```bash
lzc-cli appstore copy-image docker.gitea.com/gitea-mcp-server:<tag> --arch amd64
# → registry.lazycat.cloud/<账号>/gitea-mcp-server:<image_id>
```

复制在服务端执行，不需要 `appstore login`。当前只复制过 amd64。

## 配置与路由

- 镜像自己的 CMD 只有写在 `services.<name>` 下才会保留；`application.image` 会被系统换成 `/lzcinit/<包名> …`，镜像进程根本不启动（表现是容器 running 但 8080 没人监听、health 一直 starting）。
- `MCP_MODE=http` 让镜像默认 CMD 走 HTTP 传输，端口 8080，端点 `/mcp`、`/healthz`。其余配置全走环境变量：`GITEA_HOST`、`GITEA_ACCESS_TOKEN`（留空即凭据直通），以及 `GITEA_READONLY`、`GITEA_TOOLS`、`GITEA_SCOPES`、`GITEA_MCP_OAUTH` 等上游选项，本包未全部暴露成部署参数。
- `/mcp`、`/healthz` 用 `upstreams` + `disable_trim_location: true` 原样转给服务：`routes` 会裁前缀，`/mcp` 会被裁成空路径。`upstreams` 也没有 `exec://`，拉起 app 容器里的二进制要用 `backend: http://127.0.0.1:<port>` + `backend_launch_command`。
- `public_path` 只放 `/mcp`、`/healthz`：仅关掉微服登录态，鉴权交给 gitea-mcp。
- `.lzcx` 通道实测可用（`http://app.cloud.lazycat.app.gitea-mcp.lzcx/...`）：不带 `X-HC-USER-TICKET` 直接 401，带票据就能拿到页面、`initialize`、`tools/list`（48 个工具）。gitea-mcp 只认 `Authorization`，不认这个票据头，所以两个头要一起带：票据给 ingress，`Authorization: Bearer <Gitea token>` 直通到 gitea-mcp（实测带假 token 立刻 401，说明没被 ingress 吃掉）。用真实 PAT 实测通过：`.lzcx` + 票据 + `Authorization` 能正常 `get_me`、`repo_read list_my_repos`，公网入口带同一个 token 结果一致。没配固定 `gitea_token` 又要给没有 token 的 agent/网关用时，就得在部署参数里配一个。
- `GITEA_HOST` 默认值用模板回退 `{{ .U.gitea_host | default (printf "https://gitea.%s" .S.BoxDomain) }}`，仓库里不写死微服域名。
- gitea-mcp 的 mcp-go 默认会 403 非 loopback Host，但目前经服务名转发实测正常；若日后升级出现 `/mcp` 403，改用 `127.0.0.1` 转发或加 Host 重写。

## 部署参数

`gitea_host`（string）和 `gitea_token`（secret），在客户端「应用详情 → 部署参数」里改，`lzc-cli` 没有设置参数的入口。值存在盒子上 `/lzcsys/data/system/pkgm/deploy.var/<包名>/deploy_params_value.json`；重装会不会重置它尚未验证。

**不要写 `locales`**：`locales.<lang>.params.<id>.{name,description}` 这种嵌套会让 pkgm 报 `cannot unmarshal !!map into string`，应用直接 `Status_Error`，而 spec 里没定义正确结构；参数名和描述就用中文默认值。

## 状态页

`web/main.go`（纯标准库）跑在 app 容器，默认监听 `127.0.0.1:3001`（`LISTEN` 可改）：`/` 出页面、`/status.json` 出同样的 JSON、`/healthz` 给容器健康检查。

它读 app 容器的 `MCP_TARGET`、`GITEA_HOST`、`GITEA_TOKEN_SET`（模板按 `.U.gitea_token` 是否为空渲染成 set/unset，token 本身不进 app 容器）。三路探活：`{MCP_TARGET}/healthz`、`{GITEA_HOST}/api/v1/version`、POST `{MCP_TARGET}/mcp` 取 `initialize` 的 `result.serverInfo.version`（响应可能是 SSE，按 `data: ` 行解析）。页面 5 秒轮询一次，版本也每次现取，不要加缓存。

## 导出的资源

同一个包同时导出 `mcp-providers` 和 `skills`（`lzc-build.yml` 的 `resource_exports`），resource-id 都是 `gitea-mcp`，装好后投影到 `/lzcapp/run/resources/{skills,mcp-providers}/cloud.lazycat.app.gitea-mcp/gitea-mcp/`。

SKILL.md 的 frontmatter 只有 `name` + `description`，`description` 说清「什么时候用」（用户要操作 Gitea 的仓库/Issue/PR/Actions 时）。正文按使用路径分三档：默认走小龙猫的 `tools/call`（带 `mcp_hub_` 前缀，调用方控制不了请求头）；报 `token is required` / 401 就请管理员配固定 `gitea_token`，并说明固定令牌等于共用一个 Gitea 身份、管理员令牌会让所有人都有管理员权限；需要区分身份时改用公网 `https://gitea-mcp.<微服域名>/mcp` 自带 `Authorization`。和微服里其它 skill（如 `cloud.lazycat.app.ignispro`）同一套写法。

凭据怎么进服务端：gitea-mcp 只认 `Authorization`。`lzc-mcp-gateway` 的 supervisor 只往每个上游注入 `X-HC-USER-TICKET`（`supervisor/main.go:782`），不注入 `Authorization`——注意那是**网关项目**的行为，不能当成小龙猫的能力结论，小龙猫的客户端配置没有验证过。无论走哪个客户端，没有自定义头通道时都靠部署参数里的固定 `gitea_token`；要让网关这条路也带令牌，需要在网关侧加「按上游注入 Authorization」（mcp-proxy 的 config 支持 `headers`）。

注意：网关的 aggregator 只在**启动时**扫一次 `/lzcapp/run/resources/skills`（`scanSkills()` 无重扫），新装的 skill 要重启网关容器才会出现在 `list_servers` 的 skill 标记和 `read_skill` 里。

## 图标

`lzc-icon.png` 是 512×512 PNG（Gitea 杯子 + 右下角 MCP 标签）。LPK 只收 PNG——校验扩展名和 PNG 魔数，不限尺寸；不支持 SVG，也没有亮/暗两套，透明处会露启动器底色。换图直接替换文件再 `app install`。
