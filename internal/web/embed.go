package web

import (
	_ "embed"
	"html"
)

//go:embed admin.html
var AdminHTML string

func LoginHTML(errMsg string) string {
	msg := ""
	if errMsg != "" {
		msg = `<div style="color:#ff6b6b;margin:8px 0">` + html.EscapeString(errMsg) + `</div>`
	}
	return `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"/><meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>Admin Login</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b1220;color:#e7eefc;font-family:ui-sans-serif,system-ui}
.card{width:min(420px,92vw);background:#121a2b;border:1px solid #243049;border-radius:14px;padding:20px}
input,button{width:100%;padding:12px;border-radius:10px;border:1px solid #243049;background:#0d1526;color:#e7eefc}
button{margin-top:10px;background:#5b8cff;border:none;font-weight:700;cursor:pointer}
.muted{color:#93a0b8;font-size:12px;margin-top:8px}
</style></head><body>
<form class="card" method="post" action="/admin">
  <h2 style="margin:0 0 8px">Guard Bridge Admin</h2>
  <div class="muted">输入 ADMIN_TOKEN 后进入。页面与 API 均需鉴权。</div>
  ` + msg + `
  <div style="margin-top:12px"><input type="password" name="token" placeholder="ADMIN_TOKEN" autofocus required/></div>
  <button type="submit">登录</button>
</form>
</body></html>`
}