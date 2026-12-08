package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func itoa(n int) string { return strconv.Itoa(n) }

type hub struct {
	mu   sync.Mutex
	subs map[chan string]struct{}
}

func (h *hub) sub() chan string {
	c := make(chan string, 8)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *hub) unsub(c chan string) { h.mu.Lock(); delete(h.subs, c); h.mu.Unlock() }

func (h *hub) pub(s string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- s:
		default:
		}
	}
}

func main() {
	api := flag.String("api", "", "motte base URL")
	repo := flag.String("repo", "", "repository text, native:repo_X")
	label := flag.String("name", "motte", "repository name shown in the header")
	gf := flag.String("grant-file", "", "file holding a read grant")
	listen := flag.String("listen", "127.0.0.1:8099", "listen address")
	flag.Parse()
	a := &app{api: strings.TrimRight(*api, "/"), repo: *repo, label: *label, grantFile: *gf, hc: &http.Client{Timeout: 20 * time.Second},
		commits: map[string]*Commit{}, trees: map[string][]Entry{}, blobs: map[string][]byte{}, hub: &hub{subs: map[chan string]struct{}{}}}
	ctx := context.Background()
	refs, err := a.getRefs(ctx)
	if err != nil {
		log.Fatal(redact(err.Error()))
	}
	for _, r := range refs {
		if r.Short == defaultRef {
			_, err := a.do(ctx, "POST", "/v1/vcs/search", map[string]any{"commit": r.Commit, "pattern": "x", "limit": 1})
			a.search = err == nil
			log.Printf("search available: %v (%v)", a.search, err)
		}
	}
	go a.poll()
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.page(a.hHome))
	mux.HandleFunc("/+refs", a.page(a.hIndex))
	mux.HandleFunc("/+log/", a.page(a.hLog))
	mux.HandleFunc("/+/", a.page(a.hRev))
	mux.HandleFunc("/+search", a.page(a.hSearch))
	mux.HandleFunc("/+raw/", a.hRaw)
	mux.HandleFunc("/events", a.hEvents)
	log.Printf("listening on %s", *listen)
	log.Fatal(http.ListenAndServe(*listen, mux))
}

func (a *app) poll() {
	ctx := context.Background()
	cursor := ""
	for {
		time.Sleep(2 * time.Second)
		path := "/v1/events?limit=100&cursor=" + cursor
		if cursor == "" {
			path = "/v1/events?from=latest"
		}
		raw, err := a.do(ctx, "GET", path, nil)
		if err != nil {
			if e, ok := err.(*apiErr); ok && (e.Status == 403 || e.Status == 404) {
				log.Printf("events refused: %d %s; live updates off", e.Status, e.Code)
				return
			}
			continue
		}
		var r struct {
			Events []map[string]any
			Cursor string
		}
		if json.Unmarshal(raw, &r) != nil {
			continue
		}
		if cursor != "" && len(r.Events) > 0 {
			b, _ := json.Marshal(r.Events[len(r.Events)-1])
			a.mu.Lock()
			a.refsAt = time.Time{}
			a.mu.Unlock()
			a.hub.pub(fmt.Sprintf(`{"n":%d,"last":%s}`, len(r.Events), b))
		}
		cursor = r.Cursor
		a.live = true
	}
}

func (a *app) hEvents(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := a.hub.sub()
	defer a.hub.unsub(c)
	fmt.Fprint(w, ": hi\n\n")
	f.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-c:
			fmt.Fprintf(w, "data: %s\n\n", m)
			f.Flush()
		case <-time.After(20 * time.Second):
			fmt.Fprint(w, ": ping\n\n")
			f.Flush()
		}
	}
}

type pageData map[string]any

type handler func(ctx context.Context, r *http.Request) (string, pageData, int, error)

func (a *app) page(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		st := &stats{}
		ctx := context.WithValue(r.Context(), ctxKey{}, st)
		name, d, code, err := h(ctx, r)
		if d == nil {
			d = pageData{}
		}
		if err != nil {
			name, code = "error", 502
			if e, ok := err.(*apiErr); ok && e.Status == 404 {
				code = 404
			}
			d["Err"] = redact(err.Error())
		}
		if code == 0 {
			code = 200
		}
		d["Search"], d["Repo"] = a.search, a.label
		if _, set := d["Live"]; !set {
			d["Live"] = name == "home" || name == "log"
		}
		var buf bytes.Buffer
		if err := tpls[name].Execute(&buf, d); err != nil {
			http.Error(w, redact(err.Error()), 500)
			return
		}
		ms := time.Since(start).Milliseconds()
		out := buf.String()
		log.Printf("%d %s %dms calls=%d", code, r.URL.RequestURI(), ms, st.calls.Load())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Server-Timing", fmt.Sprintf("page;dur=%d, motte;desc=\"%d calls\"", ms, st.calls.Load()))
		w.WriteHeader(code)
		w.Write([]byte(out))
	}
}

type RefRow struct {
	Ref     Ref
	Pos     int
	Subject string
	When    time.Time
}

func (a *app) hIndex(ctx context.Context, r *http.Request) (string, pageData, int, error) {
	refs, err := a.getRefs(ctx)
	if err != nil {
		return "", nil, 0, err
	}
	rows := make([]RefRow, len(refs))
	var wg sync.WaitGroup
	for i, rf := range refs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows[i].Ref = rf
			if c, err := a.commit(ctx, rf.Commit); err == nil {
				rows[i].Subject, rows[i].When = c.Subject, c.When
			}
			if !rf.Tag {
				rows[i].Pos = a.position(ctx, rf.Commit, rf.Short)
			}
		}()
	}
	wg.Wait()
	var br, tg []RefRow
	for _, x := range rows {
		if x.Ref.Tag {
			tg = append(tg, x)
		} else {
			br = append(br, x)
		}
	}
	return "index", pageData{"Title": "refs", "Branches": br, "Tags": tg}, 0, nil
}

type LogRow struct {
	Pos      int
	Ref      string
	C        *Commit
	ShortSha string
}

const pageSize = 50

func (a *app) hLog(ctx context.Context, r *http.Request) (string, pageData, int, error) {
	text := strings.TrimPrefix(r.URL.Path, "/+log/")
	rev, ok := a.resolve(ctx, text, true)
	if !ok {
		return "", nil, 404, &apiErr{404, "vcs_not_found", "unknown revision " + text}
	}
	start, pos, ref := rev.Sha, rev.Pos, rev.Ref
	if ref != "" && pos == 0 {
		pos = a.position(ctx, start, ref)
	}
	if v := r.URL.Query().Get("from"); v != "" && ref != "" {
		n, _ := strconv.Atoi(v)
		sha, err := a.atPosition(ctx, ref, n)
		if err != nil {
			return "", nil, 0, err
		}
		start, pos = sha, n
	}
	if v := r.URL.Query().Get("start"); v != "" {
		start = v
	}
	var chain []*Commit
	cur := start
	for len(chain) < pageSize+1 && cur != "" {
		cs, err := a.walk(ctx, cur, 120)
		if err != nil {
			return "", nil, 0, err
		}
		if len(cs) == 0 {
			break
		}
		a.mu.Lock()
		for cur != "" && len(chain) < pageSize+1 {
			c := a.commits[cur]
			if c == nil {
				break
			}
			chain = append(chain, c)
			if len(c.Parents) == 0 {
				cur = ""
			} else {
				cur = c.Parents[0]
			}
		}
		a.mu.Unlock()
	}
	var rows []LogRow
	next := ""
	for i, c := range chain {
		if i == pageSize {
			if pos > 0 {
				next = fmt.Sprintf("/+log/%s?from=%d", ref, pos-i)
			} else {
				next = "/+log/" + text + "?start=" + c.Sha
			}
			break
		}
		lr := LogRow{Ref: ref, C: c, ShortSha: c.Sha[:10]}
		if pos > 0 {
			lr.Pos = pos - i
		}
		rows = append(rows, lr)
	}
	title := text
	if pos > 0 && !strings.Contains(text, "@") {
		title = fmt.Sprintf("%s (tip %s@%d)", text, ref, pos)
	}
	return "log", pageData{"Title": "log " + title, "Name": title, "Rows": rows, "Next": next}, 0, nil
}

func (a *app) revAndPath(ctx context.Context, rest string) (*Rev, string, bool) {
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	for i := len(segs); i >= 1; i-- {
		if rv, ok := a.resolve(ctx, strings.Join(segs[:i], "/"), i == 1); ok {
			return rv, strings.Join(segs[i:], "/"), true
		}
	}
	return nil, "", false
}

type Crumb struct{ Name, URL string }

func (a *app) hRev(ctx context.Context, r *http.Request) (string, pageData, int, error) {
	rest := strings.TrimPrefix(r.URL.Path, "/+/")
	rv, path, ok := a.revAndPath(ctx, rest)
	if !ok {
		return "", nil, 404, &apiErr{404, "vcs_not_found", "unknown revision in " + rest}
	}
	c, err := a.commit(ctx, rv.Sha)
	if err != nil {
		return "", nil, 0, err
	}
	pos, ref := rv.Pos, rv.Ref
	if pos == 0 {
		if ref == "" {
			ref = defaultRef
		}
		pos = a.position(ctx, rv.Sha, ref)
	}
	if pos == 0 {
		ref = ""
	}
	revURL := "/+/" + rv.Text
	if pos > 0 {
		revURL = fmt.Sprintf("/+/%s@%d", ref, pos)
	}
	trailing := strings.HasSuffix(rest, "/")
	if path == "" && !trailing {
		return a.commitPage(ctx, c, rv, ref, pos, revURL)
	}
	return a.treePage(ctx, c, rv, path, revURL, ref, pos)
}

type Parent struct {
	Sha, Subject, URL string
}

func (a *app) commitPage(ctx context.Context, c *Commit, rv *Rev, ref string, pos int, revURL string) (string, pageData, int, error) {
	var ps []Parent
	for i, p := range c.Parents {
		pp := Parent{Sha: p, URL: "/+/" + p}
		if i == 0 && pos > 1 {
			pp.URL = fmt.Sprintf("/+/%s@%d", ref, pos-1)
		}
		if pc, err := a.commit(ctx, p); err == nil {
			pp.Subject = pc.Subject
		}
		ps = append(ps, pp)
	}
	changes := a.commitDiff(ctx, c)
	adds, dels := 0, 0
	for _, x := range changes {
		for _, l := range x.Lines {
			if l.Kind == '+' {
				adds++
			} else if l.Kind == '-' {
				dels++
			}
		}
	}
	posText := ""
	if pos > 0 {
		posText = fmt.Sprintf("%s@%d", ref, pos)
	}
	return "commit", pageData{"Title": c.Subject, "C": c, "Parents": ps, "Changes": changes, "Pos": posText, "RevURL": revURL,
		"Adds": adds, "Dels": dels, "Log": logURL(ref, pos, c.Sha), "PosRef": ref, "PosN": pos}, 0, nil
}

func logURL(ref string, pos int, sha string) string {
	if pos > 0 {
		return fmt.Sprintf("/+log/%s@%d", ref, pos)
	}
	return "/+log/" + sha
}

type DirRow struct {
	Name, URL, Mode string
	Size            string
	Dir             bool
}

type CodeLine struct {
	N    int
	Text string
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (a *app) treePage(ctx context.Context, c *Commit, rv *Rev, path, revURL, ref string, pos int) (string, pageData, int, error) {
	path = strings.Trim(path, "/")
	sha, mode := c.Tree, "40000"
	var crumbs []Crumb
	acc := ""
	if path != "" {
		for _, seg := range strings.Split(path, "/") {
			es, err := a.tree(ctx, sha)
			if err != nil {
				return "", nil, 0, err
			}
			found := false
			for _, e := range es {
				if e.Name == seg {
					sha, mode, found = e.Sha, e.Mode, true
					break
				}
			}
			if !found {
				return "", nil, 404, &apiErr{404, "vcs_path_not_found", path}
			}
			acc += "/" + seg
			crumbs = append(crumbs, Crumb{seg, revURL + acc + func() string {
				if mode == "40000" {
					return "/"
				}
				return ""
			}()})
		}
	}
	base := pageData{"Crumbs": crumbs, "RevURL": revURL, "RevText": strings.TrimPrefix(revURL, "/+/"), "Path": path, "C": c, "Title": "/" + path}
	if mode == "40000" {
		es, err := a.tree(ctx, sha)
		if err != nil {
			return "", nil, 0, err
		}
		base["Rows"] = dirRows(es, path, revURL)
		base["ReadmeName"], base["Readme"] = a.readme(ctx, es, path, strings.TrimPrefix(revURL, "/+/"))
		return "tree", base, 0, nil
	}
	b, err := a.blob(ctx, sha)
	if err != nil {
		return "", nil, 0, err
	}
	base["Size"] = humanSize(int64(len(b)))
	switch {
	case len(b) > maxDiffBlob:
		base["Note"] = "file over 1 MiB, not shown"
	case bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b):
		base["Note"] = "binary file"
	default:
		var lines []CodeLine
		for i, l := range splitLines(b) {
			if i >= 5000 {
				base["Note"] = "truncated at 5000 lines"
				break
			}
			lines = append(lines, CodeLine{i + 1, l})
		}
		base["Lines"] = lines
	}
	return "file", base, 0, nil
}

func (a *app) hSearch(ctx context.Context, r *http.Request) (string, pageData, int, error) {
	q := r.URL.Query().Get("q")
	d := pageData{"Title": "search", "Q": q}
	if !a.search || q == "" {
		return "search", d, 0, nil
	}
	rf, ok := a.findRef(ctx, defaultRef)
	if !ok {
		return "search", d, 0, nil
	}
	raw, err := a.do(ctx, "POST", "/v1/vcs/search", map[string]any{"commit": rf.Commit, "pattern": q, "ignore_case": true, "limit": 50})
	if err != nil {
		return "", nil, 0, err
	}
	var res struct {
		Files []struct {
			Path  string
			Lines []struct {
				Number int
				Text   string
			}
		}
		Complete bool
		Reason   string
	}
	json.Unmarshal(raw, &res)
	pos := a.position(ctx, rf.Commit, rf.Short)
	rev := "main"
	if pos > 0 {
		rev = fmt.Sprintf("main@%d", pos)
	}
	d["Res"], d["Rev"], d["Complete"], d["Reason"] = res.Files, rev, res.Complete, res.Reason
	return "search", d, 0, nil
}

var tpls = map[string]*template.Template{}

var funcs = template.FuncMap{
	"date": func(t time.Time) string { return t.Format("2006-01-02 15:04") },
	"inc":  func(n int) int { return n + 1 },
	"kind": func(k byte) string { return string(rune(k)) },
	"cls": func(k byte) string {
		switch k {
		case '+':
			return "add"
		case '-':
			return "del"
		case '@':
			return "gap"
		}
		return ""
	},
}

func init() {
	base := template.Must(template.New("layout").Funcs(funcs).Parse(layout))
	for name, src := range pages {
		tpls[name] = template.Must(template.Must(base.Clone()).Parse(src))
	}
	_ = os.Stderr
}

func dirRows(es []Entry, path, revURL string) []DirRow {
	var rows []DirRow
	for _, e := range es {
		row := DirRow{Name: e.Name, Mode: e.Mode, Dir: e.IsDir()}
		p := e.Name
		if path != "" {
			p = path + "/" + e.Name
		}
		row.URL = revURL + "/" + p
		if e.IsDir() {
			row.URL += "/"
			row.Name += "/"
		} else if e.HasSize {
			row.Size = humanSize(e.Size)
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Dir && !rows[j].Dir })
	return rows
}

// hHome is the repository home: the root of the default branch and its README, as a forge shows it.
func (a *app) hHome(ctx context.Context, r *http.Request) (string, pageData, int, error) {
	if r.URL.Path != "/" {
		return "", nil, 404, &apiErr{404, "not_found", "no such page"}
	}
	rf, ok := a.findRef(ctx, defaultRef)
	if !ok {
		return "", nil, 404, &apiErr{404, "vcs_not_found", "no " + defaultRef + " branch"}
	}
	c, err := a.commit(ctx, rf.Commit)
	if err != nil {
		return "", nil, 0, err
	}
	es, err := a.tree(ctx, c.Tree)
	if err != nil {
		return "", nil, 0, err
	}
	pos := a.position(ctx, rf.Commit, defaultRef)
	rev := rf.Commit
	if pos > 0 {
		rev = fmt.Sprintf("%s@%d", defaultRef, pos)
	}
	revURL := "/+/" + rev
	d := pageData{"Title": defaultRef, "Ref": defaultRef, "Pos": pos, "RevURL": revURL, "C": c, "Sha": rf.Commit,
		"Rows": dirRows(es, "", revURL)}
	d["ReadmeName"], d["Readme"] = a.readme(ctx, es, "", rev)
	return "home", d, 0, nil
}
