# gitea-mcp

懒猫微服 LPK 项目：把 `docker.gitea.com/gitea-mcp-server` 包成 `cloud.lazycat.app.gitea-mcp`，在微服上以 HTTP 传输跑 MCP 服务。

## 构建与部署

```bash
lzc-cli project lint                 # 静态校验
lzc-cli project deploy               # 开发态（.dev 包名），改完立刻生效
lzc-cli project release -o gitea-mcp.lpk
lzc-cli app install ./gitea-mcp.lpk  # 正式安装
```

`project deploy` / `project info` / `project exec` 走 debug bridge，会调用 `ssh`：沙箱若回落到 workspace-write，`/etc/ssh/ssh_config.d/*.conf` 被映射成 `nobody:nobody 777`，ssh 直接拒绝，需要放宽权限。`project exec` 只能进 `app` 容器（lzcapp 镜像），进不了业务容器。

## 结构

```text
package.yml            静态元数据、权限
lzc-manifest.yml       服务 / upstreams / 环境变量模板（.U / .S 渲染）
lzc-deploy-params.yml  部署参数
lzc-build.yml          release 构建（buildscript + contentdir）+ resource_exports
build.sh               编 web/ 到 dist/，dist 进 contentdir
web/main.go            状态页：读 app 容器环境变量 + 探活 /status.json
resources/mcp-providers/gitea-mcp/mcp.yml   导出的 mcp-provider
```

## 坑（都实测过）

1. **镜像必须先从官方源复制。** `lzc-cli appstore copy-image docker.gitea.com/gitea-mcp-server:<tag> --arch amd64` 会在服务端拉取并吐出 `registry.lazycat.cloud/<账号>/gitea-mcp-server:<image_id>`。微服拉不到 `docker.gitea.com`，manifest 里不能写上游原始地址。copy-image 不需要 `appstore login`。
2. **`application.image` 不会跑镜像自己的 CMD。** 系统把 app 容器命令替换成 `/lzcinit/<包名> -listen :80 -grpc_listen :81`，镜像 CMD 被丢掉，表现为容器 running 但 `127.0.0.1:8080` 没人监听、health 一直 starting。要跑镜像自身进程必须用 `services.<name>`，路由指向服务名。
3. **`lzc-deploy-params.yml` 的 `locales` 不能按 manifest 那套嵌套写。** 写 `locales.<lang>.params.<id>.{name,description}` 会让 pkgm 报 `yaml: unmarshal errors: cannot unmarshal !!map into string`，应用直接 `Status_Error`（报错行号正是 locale 里那两个 `name:`）。spec 里也没定义结构，当前不写 locales。
4. **gitea-mcp 的 Host 校验没拦住。** 它的 mcp-go SDK 默认 403 非 loopback Host（`DisableLocalhostProtection` 只在 `-oauth` 时开），但实测经 `/=http://<service>:8080` 转发后 `/mcp` 正常 200，未被拦。如日后升级出现 403，改走 `/=http://127.0.0.1:<port>` 或加 Host 重写代理。
5. `lzc-cli project exec` 进不去 distroless 镜像（gitea-mcp 镜像没有 `mkdir`/`sh`），排查用 `lzc-cli docker inspect/logs/ps`。
6. **`upstreams` 里没有 `exec://` 语义。** 想用 app 容器里的自写二进制，必须写 `backend: http://127.0.0.1:3001` + `backend_launch_command: /lzcapp/pkg/content/web`；直接把 `backend` 写成 `exec://3001,...` 会得到 connection refused，app 容器 health 一直 starting。
7. 精确路径要给 MCP 服务时用 `upstreams` + `disable_trim_location: true`（`routes` 会裁前缀，`/mcp` 被裁成空路径后 404）。`public_path` 仍按路径匹配，不受 routes/upstreams 影响。

## 状态页

`web/main.go`（纯标准库，~250 行）跑在 app 容器，监听 `127.0.0.1:3001`，`/` 出 HTML、`/status.json` 出 JSON、`/healthz` 给容器健康检查。它读的是 **app 容器**的环境变量：`GITEA_HOST`、`GITEA_TOKEN_SET`（模板里按 `.U.gitea_token` 是否为空渲染成 set/unset）、`MCP_TARGET`。token 本身不进 app 容器，页面只显示「已设置/未设置」。`LZC_OS_VERSION` 已按用户要求删掉——它只是把 `.S.OSVersion` 显示到页面副标题，gitea-mcp 不认这个变量。

探活两条：`{MCP_TARGET}/healthz` 和 `{GITEA_HOST}/api/v1/version`（后者是 Gitea 匿名接口，顺带拿版本号）。再加一条取 MCP 服务端版本：POST `{MCP_TARGET}/mcp` 的 `initialize`，读 `result.serverInfo.version`；响应可能是 SSE，要按 `data: ` 行解析。版本跟随 5 秒轮询一起取（无缓存），也就是每次刷新多一个 initialize 请求；这是用户明确要的行为，别再自作主张加缓存。

版式：单列堆叠。第一行两卡（运行状态、端点），下面「部署参数」和「客户端配置」各占全宽。运行状态卡底是最后检查时间 + `status.json` 链接（已无独立 footer）。客户端配置卡里是两空格缩进的 JSON + 复制按钮 + 「怎么拿 Gitea 访问令牌」的 `<details>` 原生折叠说明。

**不要为了「一屏装下」压缩版式**：试过两列紧凑版（缩间距、JSON 压成单行），用户反馈太挤，已回退。保持现在的宽松间距。踩过的 CSS 坑：grid/flex 里的卡片要 `min-width:0`，复制那一行不能用 `.row`（`.row span:first-child{flex:none}` 会让说明不换行，把按钮挤出去）。

页面底部给一段可直接复制的 `mcpServers` JSON：`clientEntry()` 用有序 struct + `Encoder.SetEscapeHTML(false)` 生成（否则 `<>` 会被转成 `\u003c`），没设固定 token 时带 `Authorization: Bearer <GITEA_TOKEN>` 占位，设了就只给 URL。JSON 放进 `<pre>` 由 html/template 转义，显示和复制的都是原字符。

## 部署参数的存放

盒子上每个包一份：`/lzcsys/data/system/pkgm/deploy.var/<包名>/deploy_params_value.json`（本项目实测内容 `{"gitea_host":"","gitea_token":""}`）。

参数只在客户端「应用详情 → 部署参数」里改；`lzc-cli` 没有设置参数的入口。

**「CLI 重装会不会重置参数」尚未验证**：2026-12-02 那次 token 变空，用户确认是自己手动删的。观察到的只是文件 mtime 紧跟 install——不足以定论（也可能是随后的人工操作）。要结论就做一次对照：客户端填个值 → CLI 装一次 → 读这个文件。要看旧版本残留可以 `lzc-cli docker run --rm -v /lzcsys/data/system/pkgm:/p:ro registry.lazycat.cloud/lzc/lzcapp:3.20.3-2 sh -c 'cat /p/deploy.var/<包名>/deploy_params_value.json'` 读。

## 运行要点

- 镜像 CMD + `MCP_MODE=http` 即 HTTP 传输，端口 8080，端点 `/mcp`、`/healthz`；`GITEA_HOST`、`GITEA_ACCESS_TOKEN` 等全部走环境变量。
- `GITEA_HOST` 默认值用模板回退：`{{ .U.gitea_host | default (printf "https://gitea.%s" .S.BoxDomain) }}`，repo 里不写死具体微服域名。
- `public_path` 只覆盖 `/mcp`、`/healthz`；`X-HC-USER-TICKET` 不被 gitea-mcp 识别，`.lzcx` 应用间访问要靠部署参数里的固定 token。

## 图标

`lzc-icon.png`（v0.1.4）用的是「Gitea 杯子主体 + 右下角 MCP 圆角标签」版：浅米色圆角卡片、杯子缩放到 0.84 宽居中、右下角深色标签描白边写 MCP。同名备份在 `icons/icon-badge.png`。

图标只用 Pillow 脚本临时生成，脚本和原始素材都不入库（`.icon-src/` 已删除）；要换图直接替换 `lzc-icon.png`，`app install` 即可。

LPK 只认 PNG（扩展名 + PNG 魔数，不看宽高），SVG 不行；亮/暗没有两套，透明区域会露出启动器底色。上架商店需注意 Gitea logo 的品牌/授权要求。
