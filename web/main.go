// 状态页：给 gitea-mcp 应用提供一个只读的配置/运行状态页面。
// 由 lzc-manifest.yml 的 upstreams 经 backend_launch_command 拉起，监听 127.0.0.1:3001。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type probe struct {
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
	Latency string `json:"latency"`
}

type status struct {
	CheckedAt  string `json:"checked_at"`
	MCP        probe  `json:"mcp"`
	Gitea      probe  `json:"gitea"`
	GiteaVer   string `json:"gitea_version"`
	MCPVersion string `json:"mcp_version"`
}

type config struct {
	BoxName    string
	GiteaHost  string
	TokenSet   bool
	MCPURL     string
	AppDomain  string
	Lang       string
	MountPath  string
	AuthMode   string
	PackageID  string
	ServerPort string
	ClientJSON string
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// 页面文案：zh 为默认，en 依据 Accept-Language 或 ?lang=en 选择。
var i18n = map[string]map[string]string{
	"zh": {
		"boxPrefix": "微服", "status": "运行状态", "mcpSvc": "MCP 服务", "mcpVer": "MCP 版本",
		"giteaReach": "Gitea 连通", "giteaVer": "Gitea 版本", "refresh": "每 5 秒自动刷新 · 最后检查",
		"endpoint": "端点", "mcpEndpoint": "MCP 端点", "transport": "传输",
		"transportVal": "streamable-http（无状态）", "port": "服务端口", "portVal": "8080（容器内）",
		"health": "健康检查", "params": "部署参数", "giteaHost": "Gitea 地址", "fixedToken": "固定 token",
		"set": "已设置", "unset": "未设置", "authMode": "鉴权方式", "authPT": "凭据直通", "authFT": "固定 token",
		"paramsHintA":   "凭据直通 = 每个客户端自带 Gitea token；固定 token = 给没带凭据的调用兜底。",
		"paramsHintB":   "改这些值前要先关闭本页面，再去 应用详情 → 部署参数，可调 gitea_host 与 gitea_token。",
		"client":        "客户端配置",
		"copyHintUnset": "复制到 MCP 客户端的配置里即可；记得把 <GITEA_TOKEN> 换成你自己的 Gitea 访问令牌。",
		"copyHintSet":   "复制到 MCP 客户端的配置里即可；已设置固定 token，客户端不带 Authorization 也能调。",
		"copy":          "复制", "copied": "已复制", "copyManual": "按 Ctrl+C",
		"tokenGuide": "怎么拿 Gitea 访问令牌？",
		"g1":         "用你的账号登录", "g2": "右上角头像 → 设置 → 应用 → 生成令牌（Settings → Applications → Generate New Token），起个能认出来的名字。",
		"g3":           "勾选 scope：只读够用就选 read:repository、read:user 这类；要建 issue、推分支再加对应的 write:*。",
		"g4":           "生成后立刻复制——令牌只显示这一次，关掉就看不到了。",
		"g5":           "把它填进 MCP 客户端的 Authorization: Bearer <token>，或粘到部署参数 gitea_token 当固定 token。",
		"guideNote":    "权限按需最小化：只读场景别给写权限。",
		"pillChecking": "检查中", "pillOK": "正常", "pillBad": "异常", "pillReach": "可达",
		"pillUnreach": "不可达", "pillFail": "状态读取失败",
	},
	"en": {
		"boxPrefix": "Microserver", "status": "Runtime", "mcpSvc": "MCP service", "mcpVer": "MCP version",
		"giteaReach": "Gitea", "giteaVer": "Gitea version", "refresh": "Refreshed every 5s · Last check",
		"endpoint": "Endpoint", "mcpEndpoint": "MCP endpoint", "transport": "Transport",
		"transportVal": "streamable-http (stateless)", "port": "Server port", "portVal": "8080 (in container)",
		"health": "Health check", "params": "Deployment parameters", "giteaHost": "Gitea URL",
		"fixedToken": "Fixed token", "set": "Set", "unset": "Not set", "authMode": "Auth mode",
		"authPT": "Credentials passthrough", "authFT": "Fixed token",
		"paramsHintA":   "Credentials passthrough = each client brings its own Gitea token; a fixed token is the fallback for callers that cannot send one.",
		"paramsHintB":   "To change them, close this page first, then open App details → Deployment parameters and edit gitea_host / gitea_token.",
		"client":        "Client configuration",
		"copyHintUnset": "Paste it into your MCP client; replace <GITEA_TOKEN> with your own Gitea token.",
		"copyHintSet":   "Paste it into your MCP client; a fixed token is configured, so clients work without an Authorization header.",
		"copy":          "Copy", "copied": "Copied", "copyManual": "Press Ctrl+C",
		"tokenGuide": "How do I get a Gitea token?",
		"g1":         "and sign in with your account.", "g2": "Avatar → Settings → Applications → Generate New Token, and give it a recognizable name.",
		"g3":           "Pick scopes: read:repository and read:user cover reading; add the matching write:* scopes only if you need to file issues, push branches and so on.",
		"g4":           "Copy it right away — the token is shown only once.",
		"g5":           "Put it into the MCP client's Authorization: Bearer <token>, or paste it into the gitea_token deployment parameter as a fixed token.",
		"guideNote":    "Keep permissions minimal — do not grant write scopes for read-only use.",
		"pillChecking": "checking", "pillOK": "OK", "pillBad": "error", "pillReach": "reachable",
		"pillUnreach": "unreachable", "pillFail": "status unavailable",
	},
}

// pickLang 优先用 ?lang=，其次 Accept-Language，只区分 zh / en。
func pickLang(r *http.Request) string {
	if v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang"))); strings.HasPrefix(v, "en") {
		return "en"
	} else if strings.HasPrefix(v, "zh") {
		return "zh"
	}
	al := strings.ToLower(r.Header.Get("Accept-Language"))
	if i := strings.Index(al, "en"); i >= 0 {
		if j := strings.Index(al, "zh"); j < 0 || i < j {
			return "en"
		}
	}
	return "zh"
}

func loadConfig() config {
	host := env("GITEA_HOST", "https://gitea.com")
	domain := os.Getenv("LAZYCAT_APP_DOMAIN")
	tokenSet := env("GITEA_TOKEN_SET", "") == "set"
	auth := "authPT"
	if tokenSet {
		auth = "authFT"
	}
	client := &bytes.Buffer{}
	enc := json.NewEncoder(client)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(clientConfig{MCPServers: map[string]clientServer{
		"gitea": clientEntry(domain, tokenSet),
	}})
	return config{
		BoxName:    os.Getenv("LAZYCAT_BOX_NAME"),
		ClientJSON: strings.TrimRight(client.String(), "\n"),
		GiteaHost:  host,
		TokenSet:   tokenSet,
		AppDomain:  domain,
		MCPURL:     "https://" + domain + "/mcp",
		MountPath:  "/",
		AuthMode:   auth,
		PackageID:  os.Getenv("LAZYCAT_APP_ID"),
		ServerPort: "portVal",
	}
}

// clientEntry 生成客户端 mcpServers 条目：没配固定 token 时把 Authorization 头写进去，
// 已配固定 token 时客户端只给 URL 即可（也能自带 token 覆盖）。
type clientServer struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

type clientConfig struct {
	MCPServers map[string]clientServer `json:"mcpServers"`
}

func clientEntry(domain string, tokenSet bool) clientServer {
	e := clientServer{Type: "http", URL: "https://" + domain + "/mcp"}
	if !tokenSet {
		e.Headers = map[string]string{"Authorization": "Bearer <GITEA_TOKEN>"}
	}
	return e
}

func httpGet(url string, timeout time.Duration) (int, []byte, time.Duration, error) {
	c := &http.Client{Timeout: timeout}
	start := time.Now()
	resp, err := c.Get(url)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		return 0, nil, took, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, body, took, err
}

func checkMCP() probe {
	target := env("MCP_TARGET", "http://127.0.0.1:8080")
	code, body, took, err := httpGet(target+"/healthz", 2*time.Second)
	if err != nil {
		return probe{OK: false, Detail: err.Error(), Latency: took.String()}
	}
	ok := code == 200 && strings.HasPrefix(strings.TrimSpace(string(body)), "ok")
	detail := fmt.Sprintf("HTTP %d", code)
	return probe{OK: ok, Detail: detail, Latency: took.String()}
}

func checkGitea() (probe, string) {
	host := strings.TrimSuffix(env("GITEA_HOST", "https://gitea.com"), "/")
	code, body, took, err := httpGet(host+"/api/v1/version", 4*time.Second)
	if err != nil {
		return probe{OK: false, Detail: err.Error(), Latency: took.String()}, ""
	}
	var v struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(body, &v)
	if code != 200 {
		return probe{OK: false, Detail: fmt.Sprintf("HTTP %d", code), Latency: took.String()}, ""
	}
	return probe{OK: true, Detail: "HTTP 200", Latency: took.String()}, v.Version
}

func fetchMCPVersion() string {
	const body = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"gitea-mcp-status","version":"1"}}}`
	req, err := http.NewRequest(http.MethodPost, env("MCP_TARGET", "http://127.0.0.1:8080")+"/mcp", strings.NewReader(body))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	if v := serverVersion(raw); v != "" {
		return v
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "data: ") {
			if v := serverVersion([]byte(strings.TrimPrefix(line, "data: "))); v != "" {
				return v
			}
		}
	}
	return ""
}

func serverVersion(raw []byte) string {
	var env struct {
		Result struct {
			ServerInfo struct {
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &env) == nil {
		return env.Result.ServerInfo.Version
	}
	return ""
}

func collect() status {
	m := checkMCP()
	g, ver := checkGitea()
	return status{
		CheckedAt:  time.Now().Format("2006-01-02 15:04:05"),
		MCP:        m,
		Gitea:      g,
		GiteaVer:   ver,
		MCPVersion: fetchMCPVersion(),
	}
}

var pageTpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{ .C.Lang }}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<base href="/">
<title>Gitea MCP · {{ .T.status }}</title>
<style>
  :root{--bg:#f7f5ef;--card:#fff;--ink:#1f2a16;--muted:#6b7a5e;--line:#e2ddcd;
        --ok:#428f29;--okbg:#e8f3e2;--bad:#b3402f;--badbg:#fbe9e6}
  @media (prefers-color-scheme:dark){
    :root{--bg:#12160f;--card:#1b2117;--ink:#e8efe1;--muted:#93a287;--line:#2c3527;
          --ok:#8fc973;--okbg:#20301a;--bad:#e08e80;--badbg:#3a201c}
  }
  *{box-sizing:border-box}
  body{margin:0;padding:28px 20px 48px;background:var(--bg);color:var(--ink);
       font:15px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",sans-serif}
  .wrap{max-width:820px;margin:0 auto}
  header{display:flex;align-items:center;gap:12px;margin-bottom:18px}
  .dot{width:34px;height:34px;border-radius:12px;background:var(--ok);flex:none;
       display:grid;place-items:center;color:#fff;font-weight:700;font-size:15px}
  h1{font-size:19px;margin:0;font-weight:650;letter-spacing:.2px}
  .sub{color:var(--muted);font-size:13px;margin-top:2px}
  .grid{display:grid;gap:12px;grid-template-columns:1fr 1fr}
  @media (max-width:600px){.grid{grid-template-columns:1fr}}
  .card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:16px 18px;min-width:0}
  .card h2{font-size:13px;margin:0 0 10px;color:var(--muted);font-weight:600;
           text-transform:uppercase;letter-spacing:.06em}
  .row{display:flex;justify-content:space-between;gap:14px;padding:7px 0;
       border-bottom:1px dashed var(--line);font-size:14px}
  .row:last-child{border-bottom:0;padding-bottom:0}
  .row span:first-child{color:var(--muted);flex:none}
  .row span:last-child{text-align:right;overflow-wrap:anywhere;min-width:0;font-variant-numeric:tabular-nums}
  code{font:13px/1.4 ui-monospace,SFMono-Regular,Menlo,monospace;
       background:rgba(127,127,127,.12);padding:1px 5px;border-radius:5px}
  .pill{display:inline-flex;align-items:center;gap:6px;padding:3px 10px;border-radius:999px;
        font-size:13px;font-weight:600}
  .pill.ok{background:var(--okbg);color:var(--ok)}
  .pill.bad{background:var(--badbg);color:var(--bad)}
  .hint{color:var(--muted);font-size:12.5px;margin-top:10px}
  details{margin-top:12px;border:1px solid var(--line);border-radius:10px;padding:0 14px}
  details[open]{padding-bottom:14px}
  summary{cursor:pointer;padding:11px 0;font-size:13.5px;font-weight:600;color:var(--ink);list-style:none}
  summary::-webkit-details-marker{display:none}
  summary::before{content:"▸";display:inline-block;width:16px;color:var(--muted)}
  details[open] summary::before{content:"▾"}
  details ol{margin:2px 0 0;padding-left:22px;font-size:14px}
  details li{margin:7px 0}
  details a{color:var(--ok)}
  pre{margin:0;padding:12px 14px;background:rgba(127,127,127,.10);border:1px solid var(--line);
      border-radius:10px;overflow-x:auto;font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,monospace;
      color:var(--ink);white-space:pre}
  button{font:inherit;font-size:13px;font-weight:600;padding:6px 14px;border-radius:8px;cursor:pointer;
         border:1px solid var(--ok);background:var(--okbg);color:var(--ok)}
  button:active{transform:translateY(1px)}
  .copyrow{display:flex;align-items:flex-start;justify-content:space-between;gap:10px;padding-top:6px}
  .copyrow .hint{flex:1;min-width:0;margin:0}
  @media (max-width:600px){
    body{padding:18px 14px 28px;font-size:14px}
    header{gap:10px;margin-bottom:14px}
    h1{font-size:17px}
    .sub{overflow-wrap:anywhere}
    .card{padding:13px 15px;border-radius:12px}
    .row{flex-direction:column;align-items:flex-start;gap:2px;padding:6px 0}
    .row span:last-child{text-align:left}
    .copyrow{flex-direction:column;align-items:stretch;gap:8px}
    .copyrow button{width:100%;padding:9px 14px}
    .hint{font-size:12px}
    pre{font-size:12.5px;padding:10px 12px;white-space:pre-wrap;overflow-wrap:anywhere;overflow-x:hidden}
    details ol{padding-left:20px;font-size:13.5px}
  }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div class="dot">MCP</div>
    <div>
      <h1>Gitea MCP Server</h1>
      <div class="sub">{{ .C.PackageID }}{{ if .C.BoxName }} · {{ .T.boxPrefix }} {{ .C.BoxName }}{{ end }}</div>
    </div>
  </header>

  <div class="grid">
    <div class="card">
      <h2>{{ .T.status }}</h2>
      <div class="row"><span>{{ .T.mcpSvc }}</span><span id="mcp"><span class="pill ok">{{ .T.pillChecking }}</span></span></div>
      <div class="row"><span>{{ .T.mcpVer }}</span><span id="mver">—</span></div>
      <div class="row"><span>{{ .T.giteaReach }}</span><span id="gitea"><span class="pill ok">{{ .T.pillChecking }}</span></span></div>
      <div class="row"><span>{{ .T.giteaVer }}</span><span id="gver">—</span></div>
      <div class="hint" style="display:flex;justify-content:space-between;gap:12px">
        <span>{{ .T.refresh }} <span id="checked">—</span></span>
        <a href="/status.json" style="color:inherit">status.json</a>
      </div>
    </div>

    <div class="card">
      <h2>{{ .T.endpoint }}</h2>
      <div class="row"><span>{{ .T.mcpEndpoint }}</span><span><code>{{ .C.MCPURL }}</code></span></div>
      <div class="row"><span>{{ .T.transport }}</span><span>{{ .T.transportVal }}</span></div>
      <div class="row"><span>{{ .T.port }}</span><span>{{ index .T .C.ServerPort }}</span></div>
      <div class="row"><span>{{ .T.health }}</span><span><code>/healthz</code></span></div>
    </div>
  </div>

  <div class="card" style="margin-top:12px">
    <h2>{{ .T.params }}</h2>
    <div class="row"><span>{{ .T.giteaHost }}</span><span><code>{{ .C.GiteaHost }}</code></span></div>
    <div class="row"><span>{{ .T.fixedToken }}</span><span>{{ if .C.TokenSet }}{{ .T.set }}{{ else }}{{ .T.unset }}{{ end }}</span></div>
    <div class="row"><span>{{ .T.authMode }}</span><span>{{ index .T .C.AuthMode }}</span></div>
    <div class="hint">{{ .T.paramsHintA }}<br>{{ .T.paramsHintB }}</div>
  </div>

  <div class="card" style="margin-top:12px">
    <h2>{{ .T.client }}</h2>
    <pre id="cfg">{{ .C.ClientJSON }}</pre>
    <div class="copyrow">
      <span class="hint">{{ if .C.TokenSet }}{{ .T.copyHintSet }}{{ else }}{{ .T.copyHintUnset }}{{ end }}</span>
      <button id="copy" type="button">{{ .T.copy }}</button>
    </div>

    <details>
      <summary>{{ .T.tokenGuide }}</summary>
      <ol>
        <li><a href="{{ .C.GiteaHost }}" target="_blank" rel="noreferrer noopener">{{ .C.GiteaHost }}</a> — {{ .T.g1 }}</li>
        <li>{{ .T.g2 }}</li>
        <li>{{ .T.g3 }}</li>
        <li>{{ .T.g4 }}</li>
        <li>{{ .T.g5 }}</li>
      </ol>
      <div class="hint">{{ .T.guideNote }}</div>
    </details>
  </div>
</div>
<script>
const L = {{ .L }};
function pill(ok, text){
  return '<span class="pill ' + (ok ? 'ok' : 'bad') + '">' + text + '</span>';
}
async function tick(){
  try{
    const r = await fetch('/status.json?t=' + Date.now());
    const s = await r.json();
    document.getElementById('mcp').innerHTML = pill(s.mcp.ok, (s.mcp.ok?L.pillOK:L.pillBad) + ' · ' + (s.mcp.latency||''));
    document.getElementById('gitea').innerHTML = pill(s.gitea.ok, (s.gitea.ok?L.pillReach:L.pillUnreach) + ' · ' + (s.gitea.latency||''));
    document.getElementById('gver').textContent = s.gitea_version || '—';
    document.getElementById('mver').textContent = s.mcp_version || '—';
    document.getElementById('checked').textContent = s.checked_at;
  }catch(e){
    document.getElementById('mcp').innerHTML = pill(false, L.pillFail);
  }
}
document.getElementById('copy').addEventListener('click', async function(){
  const btn = this;
  const text = document.getElementById('cfg').textContent;
  try{
    await navigator.clipboard.writeText(text);
    btn.textContent = L.copied;
  }catch(e){
    const r = document.createRange(); r.selectNodeContents(document.getElementById('cfg'));
    const sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(r);
    btn.textContent = L.copyManual;
  }
  setTimeout(()=>{ btn.textContent = L.copy; }, 1800);
});

tick(); setInterval(tick, 5000);
</script>
</body>
</html>`))

func main() {
	addr := env("LISTEN", "127.0.0.1:3001")
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/status.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(collect())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		cfg := loadConfig()
		cfg.Lang = pickLang(r)
		t := i18n[cfg.Lang]
		js, _ := json.Marshal(map[string]string{
			"pillChecking": t["pillChecking"], "pillOK": t["pillOK"], "pillBad": t["pillBad"],
			"pillReach": t["pillReach"], "pillUnreach": t["pillUnreach"], "pillFail": t["pillFail"],
			"copy": t["copy"], "copied": t["copied"], "copyManual": t["copyManual"],
		})
		data := struct {
			C config
			T map[string]string
			L template.JS
		}{C: cfg, T: t, L: template.JS(js)}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := pageTpl.Execute(w, data); err != nil {
			log.Printf("render: %v", err)
		}
	})
	log.Printf("status page listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
