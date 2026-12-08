package main

const layout = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}} - oriel</title><style>
:root{--bg:#fff;--fg:#000;--txt:#444;--mut:#8a8a8a;--rule:#000;--faint:#ddd;--blue:#000;--add:#e3f4e6;--del:#fbe3e3;--hit:#fff3a8;
--mono:'Berkeley Mono','IBM Plex Mono',ui-monospace,'SF Mono',Menlo,Consolas,monospace;--sans:-apple-system,system-ui,'Helvetica Neue',sans-serif;color-scheme:light dark}
@media(prefers-color-scheme:dark){:root{--bg:#000;--fg:#ededed;--txt:#a8a8a8;--mut:#6e6e6e;--rule:#fff;--faint:#333;--blue:#ededed;--add:#0d2a14;--del:#3a1212;--hit:#3d3500}}
*{box-sizing:border-box}
html{-webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale;text-rendering:optimizeLegibility}
body{margin:0;background:var(--bg);color:var(--txt);font:14px/1.5 var(--mono)}
a{color:var(--fg);text-decoration:none}a:hover{text-decoration:underline;text-underline-offset:3px}
:focus-visible{outline:2px solid var(--blue);outline-offset:2px}
::selection{background:var(--fg);color:var(--bg)}

header,main{margin:0;padding:0 32px;max-width:1000px}
header{display:flex;align-items:baseline;gap:24px;padding-top:20px;padding-bottom:12px;}

.mark{font-weight:400;font-size:14px;color:var(--fg)}.mark:hover{text-decoration:none}
.repo{color:var(--mut)}
header nav{display:flex;gap:20px;margin-left:24px;align-items:baseline}
header nav a{color:var(--fg)}
header input{font:inherit;color:var(--fg);background:transparent;border:0;padding:0;width:14rem;border-radius:0}
header input::placeholder{color:var(--mut)}header input:focus{outline:0}header input:focus::placeholder{color:transparent}
main{padding-top:24px;padding-bottom:64px}

h1{font-size:14px;font-weight:400;margin:0 0 24px;line-height:1.3}
h2{font-size:14px;font-weight:400;margin:40px 0 0;padding-bottom:8px;}
.meta,.sha,.repo{color:var(--mut)}.sha a,a.sha{color:var(--mut)}.sha a:hover,a.sha:hover{color:var(--blue)}
.pos{color:var(--fg);font-weight:400}

.tip{display:flex;flex-wrap:nowrap;white-space:nowrap;gap:0 20px;margin-bottom:24px;}
.num{color:var(--fg)}
.num small{font-size:inherit;color:inherit}
a.num:hover{text-decoration:none}
.tip .subj{margin:0;flex:0 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis}
.tip .line{display:flex;gap:20px;flex:none}

table{border-collapse:collapse;width:100%}
th{text-align:left;font-weight:400;color:var(--mut);padding:8px 16px 8px 0;}
td{padding:5px 16px 5px 0;border-bottom:1px solid var(--faint);vertical-align:baseline}
tr:last-child td{border-bottom:0}
table.files td{padding-top:4px;padding-bottom:4px}
table.files td.sz,.r{text-align:left;white-space:nowrap}
table.files tr:hover td{background:var(--faint)}
table.files td.dir a{font-weight:400;color:var(--fg)}table.files td a{color:var(--fg)}table.files td a:hover{color:var(--blue)}
td{white-space:nowrap}td.subj{width:100%;max-width:0;overflow:hidden;text-overflow:ellipsis}.facts td:last-child{max-width:0;width:100%;overflow:hidden;text-overflow:ellipsis}td.subj a{color:var(--fg)}td.subj a:hover{color:var(--blue)}

.crumbs{font-size:14px;margin-bottom:24px;}.crumbs .meta{margin-left:12px}
.facts td{border:0;padding:2px 24px 2px 0}.facts td:first-child{color:var(--mut);width:1%;white-space:nowrap}
.msg{white-space:pre-wrap;margin:24px 0 0;padding:16px 0 0;border-top:1px solid var(--faint);font:inherit;max-width:80ch}

.file{margin:0;border-bottom:1px solid var(--faint);}
.file h3{margin:0;padding:24px 0 8px;font-size:14px;font-weight:400;display:flex;gap:16px}
.file h3 .st{color:var(--mut);font-weight:400;width:1.5ch}
.d td,.code td{padding:0 12px 0 0;border:0;white-space:pre;font:14px/1.5 var(--mono);tab-size:4}
.d td.n,.code td.n{color:var(--mut);text-align:right;width:1%;padding-right:16px;user-select:none}
.code td.n a{color:var(--mut)}.code td.n a:hover{color:var(--blue);text-decoration:none}
.d tr.add td{background:var(--add)}.d tr.del td{background:var(--del)}.d tr.gap td{color:var(--mut);padding:8px 0}
.code tr:target td{background:var(--hit)}
.body{overflow-x:auto;padding-bottom:16px}
.note{color:var(--mut);padding:8px 0 16px}
.more{margin-top:24px}

.readme{margin-top:48px}.readme .rh{margin:0;font-size:14px;font-weight:400;padding-bottom:8px;}
.md{font:14px/1.7 var(--mono);max-width:72ch;padding-top:8px}
.md h1,.md h2,.md h3,.md h4{font:inherit;color:var(--fg);border:0;padding:0}.md h1::before{content:"# ";color:var(--mut)}.md h2::before{content:"## ";color:var(--mut)}.md h3::before{content:"### ";color:var(--mut)}.md h4::before{content:"#### ";color:var(--mut)}.md strong,.md b{color:var(--fg)}
.md h1,.md h2,.md h3,.md h4{margin:32px 0 16px}
.md p,.md ul,.md ol,.md blockquote,.md table,.md pre{margin:0 0 16px}.md li+li{margin-top:4px}
.md a{color:var(--fg);text-decoration:underline;text-underline-offset:3px;text-decoration-thickness:1px}
.md code{font:inherit;color:var(--fg)}
.md pre{border-left:2px solid var(--rule);padding:4px 0 4px 16px;overflow:auto;font:14px/1.5 var(--mono)}.md pre code{background:none;padding:0;font:inherit}
.md blockquote{border-left:2px solid var(--faint);padding-left:16px;color:var(--mut)}
.md table{width:auto;font-size:14px}.md th,.md td{border:1px solid var(--rule);padding:6px 12px}
.md strong,.md b,.md th{font-weight:400}.md img{max-width:100%}.md hr{border:0;height:0;margin:24px 0}

#banner{display:none;background:var(--fg);color:var(--bg);padding:8px 24px}#banner a{color:var(--bg);text-decoration:underline}
@media(max-width:640px){header,main{padding-left:16px;padding-right:16px}header{flex-wrap:wrap;gap:8px 16px}header nav{margin-left:0;width:100%}header input{flex:1;width:auto}.hide-s{display:none}.tip{flex-wrap:wrap;row-gap:4px}.tip .subj{flex:1 1 0}.tip .line{width:100%;gap:4px 16px;flex-wrap:wrap}.crumbs .meta{white-space:nowrap}}
</style></head><body>
<div id="banner">New commits landed. <a href="">Reload</a> <span id="bmsg"></span></div>
<div class="wrap"><header><a class="mark" href="/">oriel</a><a class="repo" href="/">{{.Repo}}</a>
<nav><a href="/+log/main">log</a><a href="/+refs">refs</a>{{if .Search}}<form action="/+search"><input name="q" placeholder="search main" value="{{.Q}}" aria-label="Search main"></form>{{end}}</nav></header></div>
<main>{{template "content" .}}</main>
{{if .Live}}<script>(function(){var e;function open(){if(e)return;e=new EventSource('/events');e.onmessage=function(m){document.getElementById('banner').style.display='block';document.getElementById('bmsg').textContent='('+JSON.parse(m.data).n+')'}}function close(){if(e){e.close();e=null}}addEventListener('pagehide',close);addEventListener('pageshow',open);document.addEventListener('visibilitychange',function(){document.hidden?close():open()});if(!document.hidden)open()})()</script>{{end}}
</body></html>`

const filesTable = `<table class="files">{{range .Rows}}<tr><td class="{{if .Dir}}dir{{end}}"><a href="{{.URL}}">{{.Name}}</a></td><td class="meta sz">{{.Size}}</td></tr>{{end}}</table>{{if .Readme}}<article class="readme"><h3 class="rh">{{.ReadmeName}}</h3><div class="md">{{.Readme}}</div></article>{{end}}`

const crumbs = `<div class="crumbs"><a href="{{.RevURL}}">{{.RevText}}</a> / <a href="{{.RevURL}}/">root</a>{{range .Crumbs}} / <a href="{{.URL}}">{{.Name}}</a>{{end}}`

var pages = map[string]string{
	"error": `{{define "content"}}<h1>Something went wrong</h1><pre class="msg">{{.Err}}</pre>{{end}}`,
	"home": `{{define "content"}}<div class="tip"><a class="num" href="{{.RevURL}}">{{.Ref}}@{{if .Pos}}{{.Pos}}{{else}}{{printf "%.7s" .Sha}}{{end}}</a><span class="subj" title="{{.C.Subject}}">{{.C.Subject}}</span><span class="line"><a class="sha" href="/+/{{.Sha}}">{{printf "%.10s" .Sha}}</a><span class="meta hide-s">{{.C.Author}}</span><span class="meta">{{date .C.When}}</span><a href="/+log/{{.Ref}}">history</a></span></div>
` + filesTable + `{{end}}`,
	"index": `{{define "content"}}<h1>Branches</h1>
<table><tr><th>branch</th><th>position</th><th class="hide-s">commit</th><th>subject</th><th>date</th></tr>
{{range .Branches}}<tr><td><a href="/+log/{{.Ref.Short}}">{{.Ref.Short}}</a></td>
<td>{{if .Pos}}<a class="pos" href="/+/{{.Ref.Short}}@{{.Pos}}">{{.Pos}}</a>{{else}}<span class="meta">none</span>{{end}}</td>
<td class="sha hide-s"><a href="/+/{{.Ref.Commit}}">{{printf "%.10s" .Ref.Commit}}</a></td><td class="subj" title="{{.Subject}}">{{.Subject}}</td><td class="meta r">{{date .When}}</td></tr>{{end}}</table>
<h2>Tags</h2><table>{{range .Tags}}<tr><td><a href="/+/{{.Ref.Short}}">{{.Ref.Short}}</a></td>
<td class="sha hide-s"><a href="/+/{{.Ref.Commit}}">{{printf "%.10s" .Ref.Commit}}</a></td><td class="subj" title="{{.Subject}}">{{.Subject}}</td><td class="meta r">{{date .When}}</td></tr>{{end}}</table>{{end}}`,
	"log": `{{define "content"}}<h1>{{.Name}}</h1>
<table><tr><th>position</th><th class="hide-s">commit</th><th>subject</th><th class="hide-s">author</th><th class="hide-s">date</th></tr>
{{range .Rows}}<tr><td>{{if .Pos}}<a class="pos" href="/+/{{.Ref}}@{{.Pos}}">{{.Pos}}</a>{{end}}</td>
<td class="sha hide-s"><a href="/+/{{.C.Sha}}">{{.ShortSha}}</a></td><td class="subj" title="{{.C.Subject}}"><a href="{{if .Pos}}/+/{{.Ref}}@{{.Pos}}{{else}}/+/{{.C.Sha}}{{end}}">{{.C.Subject}}</a></td>
<td class="meta hide-s">{{.C.Author}}</td><td class="meta r hide-s">{{date .C.When}}</td></tr>{{end}}</table>
{{if .Next}}<p class="more"><a href="{{.Next}}">Older commits</a></p>{{end}}{{end}}`,
	"commit": `{{define "content"}}<div class="tip">{{if .Pos}}<span class="num">{{.PosRef}}@{{.PosN}}</span>{{end}}<span class="subj" title="{{.C.Subject}}">{{.C.Subject}}</span></div>
<table class="facts" style="margin-top:20px"><tr><td>commit</td><td class="sha">{{.C.Sha}}</td></tr>
<tr><td>author</td><td>{{.C.Author}} &lt;{{.C.Email}}&gt;</td></tr><tr><td>date</td><td>{{date .C.When}} UTC</td></tr>
{{range .Parents}}<tr><td>parent</td><td><a class="sha" href="{{.URL}}">{{printf "%.10s" .Sha}}</a> {{.Subject}}</td></tr>{{end}}
<tr><td>browse</td><td><a href="{{.RevURL}}/">files</a>&nbsp;&nbsp;&nbsp;<a href="{{.Log}}">log</a></td></tr></table>
<div class="msg">{{.C.Message}}</div>
<h2>{{len .Changes}} {{if eq (len .Changes) 1}}file{{else}}files{{end}} <span class="meta">+{{.Adds}} -{{.Dels}}</span></h2>
{{range .Changes}}<div class="file"><h3><span class="st">{{.Status}}</span><a href="{{$.RevURL}}/{{.Path}}">{{.Path}}</a></h3>
{{if .Note}}<div class="note">{{.Note}}</div>{{end}}
{{if .Lines}}<div class="body"><table class="d">{{range .Lines}}<tr class="{{cls .Kind}}"><td class="n">{{if .OldNo}}{{.OldNo}}{{end}}</td><td class="n">{{if .NewNo}}{{.NewNo}}{{end}}</td><td>{{if eq .Kind 64}}{{.Text}}{{else}}{{kind .Kind}}{{.Text}}{{end}}</td></tr>{{end}}</table></div>{{end}}</div>{{end}}{{end}}`,
	"tree": `{{define "content"}}` + crumbs + `</div>` + filesTable + `{{end}}`,
	"file": `{{define "content"}}` + crumbs + `<span class="meta">{{.Size}}</span></div>
{{if .Note}}<div class="note">{{.Note}}</div>{{end}}
{{if .Lines}}<div class="body"><table class="code">{{range .Lines}}<tr id="L{{.N}}"><td class="n"><a href="#L{{.N}}">{{.N}}</a></td><td>{{.Text}}</td></tr>{{end}}</table></div>{{end}}{{end}}`,
	"search": `{{define "content"}}<h1>{{if .Q}}{{.Q}}{{else}}Search main{{end}}</h1>
{{range .Res}}{{$p := .Path}}<div class="file"><h3><a href="/+/{{$.Rev}}/{{.Path}}">{{.Path}}</a></h3><div class="body"><table class="code">{{range .Lines}}<tr><td class="n"><a href="/+/{{$.Rev}}/{{$p}}#L{{.Number}}">{{.Number}}</a></td><td>{{.Text}}</td></tr>{{end}}</table></div></div>{{end}}
{{if .Q}}{{if not .Complete}}<p class="meta">Showing partial results: {{.Reason}}</p>{{end}}{{end}}{{end}}`,
}
