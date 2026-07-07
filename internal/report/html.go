package report

import (
	"html/template"
	"io"

	"github.com/cd4li/adbench/internal/store"
)

// HTMLData is the model passed to the HTML template.
type HTMLData struct {
	BuildID string
	Runs    []store.RunView
}

// HTML renders a self-contained HTML report for one build's runs.
func HTML(w io.Writer, buildID string, runs []store.RunView) error {
	return htmlTmpl.Execute(w, HTMLData{BuildID: buildID, Runs: runs})
}

var htmlTmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"fmtVal": fmtVal,
}).Parse(htmlSource))

const htmlSource = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>adbench report — {{.BuildID}}</title>
<style>
  :root { --bg:#0d1117; --card:#161b22; --border:#30363d; --fg:#e6edf3; --muted:#8b949e; --accent:#58a6ff; --bad:#f85149; --good:#3fb950; }
  * { box-sizing: border-box; }
  body { margin:0; padding:2rem; background:var(--bg); color:var(--fg); font:14px/1.5 ui-monospace,SFMono-Regular,Menlo,monospace; }
  h1 { font-size:1.4rem; margin:0 0 .25rem; }
  h1 .build { color:var(--accent); }
  .sub { color:var(--muted); margin-bottom:2rem; }
  .card { background:var(--card); border:1px solid var(--border); border-radius:10px; padding:1.25rem 1.5rem; margin-bottom:1.5rem; }
  .card h2 { font-size:1.05rem; margin:0 0 .75rem; display:flex; gap:.75rem; align-items:center; }
  .pill { font-size:.72rem; padding:.15rem .5rem; border-radius:99px; border:1px solid var(--border); color:var(--muted); }
  .pill.completed { color:var(--good); border-color:var(--good); }
  .pill.quarantined,.pill.failed { color:var(--bad); border-color:var(--bad); }
  table { width:100%; border-collapse:collapse; margin:.5rem 0 1rem; }
  th,td { text-align:left; padding:.35rem .6rem; border-bottom:1px solid var(--border); }
  th { color:var(--muted); font-weight:600; }
  td.num { text-align:right; font-variant-numeric:tabular-nums; }
  .test { color:var(--accent); }
  .fail { color:var(--bad); }
  details.crash { margin:.4rem 0; border:1px solid var(--bad); border-radius:8px; padding:.5rem .75rem; background:rgba(248,81,73,.06); }
  details.crash summary { cursor:pointer; color:var(--bad); font-weight:600; }
  pre { overflow-x:auto; background:#0b0e14; padding:.75rem; border-radius:6px; color:var(--muted); font-size:.8rem; }
</style>
</head>
<body>
  <h1>adbench report — <span class="build">{{.BuildID}}</span></h1>
  <div class="sub">{{len .Runs}} device run(s)</div>

  {{range .Runs}}
  <div class="card">
    <h2>{{.Serial}}
      <span class="pill">{{.Product}}/{{.Model}}</span>
      <span class="pill {{.Status}}">{{.Status}}</span>
    </h2>

    {{range .Results}}
      <div class="test">▸ {{.Label}} {{if ne .Status "pass"}}<span class="fail">[{{.Status}}] {{.Err}}</span>{{end}}</div>
      {{if .Metrics}}
      <table>
        <thead><tr><th>metric</th><th>value</th><th>unit</th></tr></thead>
        <tbody>
        {{range .Metrics}}
          <tr><td>{{.Name}}</td><td class="num">{{fmtVal .Value}}</td><td>{{.Unit}}</td></tr>
        {{end}}
        </tbody>
      </table>
      {{end}}
    {{end}}

    {{if .Crashes}}
      <h3>⚠ {{len .Crashes}} crash(es)</h3>
      {{range .Crashes}}
        <details class="crash">
          <summary>{{.Package}} [{{.Kind}}] seed={{.Seed}}</summary>
          <pre>{{.Stacktrace}}</pre>
          {{if .Logcat}}<pre>{{.Logcat}}</pre>{{end}}
        </details>
      {{end}}
    {{end}}
  </div>
  {{end}}
</body>
</html>
`
