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
lzc-manifest.yml       服务 / 路由 / 环境变量模板（.U / .S 渲染）
lzc-deploy-params.yml  部署参数
lzc-build.yml          release 构建（image-only，无 contentdir）+ resource_exports
lzc-build.dev.yml      只覆盖包名
resources/mcp-providers/gitea-mcp/mcp.yml   导出的 mcp-provider
```

## 坑（都实测过）

1. **镜像必须先从官方源复制。** `lzc-cli appstore copy-image docker.gitea.com/gitea-mcp-server:<tag> --arch amd64` 会在服务端拉取并吐出 `registry.lazycat.cloud/<账号>/gitea-mcp-server:<image_id>`。微服拉不到 `docker.gitea.com`，manifest 里不能写上游原始地址。copy-image 不需要 `appstore login`。
2. **`application.image` 不会跑镜像自己的 CMD。** 系统把 app 容器命令替换成 `/lzcinit/<包名> -listen :80 -grpc_listen :81`，镜像 CMD 被丢掉，表现为容器 running 但 `127.0.0.1:8080` 没人监听、health 一直 starting。要跑镜像自身进程必须用 `services.<name>`，路由指向服务名。
3. **`lzc-deploy-params.yml` 的 `locales` 不能按 manifest 那套嵌套写。** 写 `locales.<lang>.params.<id>.{name,description}` 会让 pkgm 报 `yaml: unmarshal errors: cannot unmarshal !!map into string`，应用直接 `Status_Error`（报错行号正是 locale 里那两个 `name:`）。spec 里也没定义结构，当前不写 locales。
4. **gitea-mcp 的 Host 校验没拦住。** 它的 mcp-go SDK 默认 403 非 loopback Host（`DisableLocalhostProtection` 只在 `-oauth` 时开），但实测经 `/=http://<service>:8080` 转发后 `/mcp` 正常 200，未被拦。如日后升级出现 403，改走 `/=http://127.0.0.1:<port>` 或加 Host 重写代理。
5. `lzc-cli project exec` 进不去 distroless 镜像（gitea-mcp 镜像没有 `mkdir`/`sh`），排查用 `lzc-cli docker inspect/logs/ps`。

## 运行要点

- 镜像 CMD + `MCP_MODE=http` 即 HTTP 传输，端口 8080，端点 `/mcp`、`/healthz`；`GITEA_HOST`、`GITEA_ACCESS_TOKEN` 等全部走环境变量。
- `GITEA_HOST` 默认值用模板回退：`{{ .U.gitea_host | default (printf "https://gitea.%s" .S.BoxDomain) }}`，repo 里不写死具体微服域名。
- `.S.OSVersion` 塞进 `LZC_OS_VERSION` 便于在容器里确认目标 lzcos（本机实测 v1.6.3）。
- `public_path` 只覆盖 `/mcp`、`/healthz`；`X-HC-USER-TICKET` 不被 gitea-mcp 识别，`.lzcx` 应用间访问要靠部署参数里的固定 token。

## 图标

`lzc-icon.png`（v0.1.4）用的是「Gitea 杯子主体 + 右下角 MCP 圆角标签」版：浅米色圆角卡片、杯子缩放到 0.84 宽居中、右下角深色标签描白边写 MCP。同名备份在 `icons/icon-badge.png`。

图标只用 Pillow 脚本临时生成，脚本和原始素材都不入库（`.icon-src/` 已删除）；要换图直接替换 `lzc-icon.png`，`app install` 即可。

LPK 只认 PNG（扩展名 + PNG 魔数，不看宽高），SVG 不行；亮/暗没有两套，透明区域会露出启动器底色。上架商店需注意 Gitea logo 的品牌/授权要求。
