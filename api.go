package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ctxKey struct{}

type stats struct{ calls atomic.Int64 }

type apiErr struct {
	Status int
	Code   string
	Msg    string
}

func (e *apiErr) Error() string { return fmt.Sprintf("motte %d %s: %s", e.Status, e.Code, e.Msg) }

type Commit struct {
	Sha, Tree, Author, Email, Message, Subject string
	Parents                                    []string
	When                                       time.Time
}

type Entry struct {
	Name, Mode, Sha string
	Size            int64
	HasSize         bool
}

func (e Entry) IsDir() bool { return e.Mode == "40000" }

type Ref struct {
	Name, Commit string
	Tag          bool
	Short        string
}

type app struct {
	api, repo, label, grantFile string
	hc                          *http.Client
	mu                          sync.Mutex
	commits                     map[string]*Commit
	trees                       map[string][]Entry
	blobs                       map[string][]byte
	refs                        []Ref
	refsAt                      time.Time
	search, live                bool
	hub                         *hub
}

func (a *app) repoPath() string {
	return strings.NewReplacer(":", "%3A", "/", "%2F").Replace(a.repo)
}

func (a *app) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	if s, ok := ctx.Value(ctxKey{}).(*stats); ok {
		s.calls.Add(1)
	}
	g, err := os.ReadFile(a.grantFile)
	if err != nil {
		return nil, fmt.Errorf("grant file: %w", err)
	}
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequestWithContext(ctx, method, a.api+path, rd)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(g)))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("motte request failed: %s", redact(err.Error()))
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct{ Code, Message string }
		}
		json.Unmarshal(raw, &e)
		return nil, &apiErr{resp.StatusCode, e.Error.Code, e.Error.Message}
	}
	return raw, nil
}

var jwtRe = regexp.MustCompile(`eyJ[A-Za-z0-9_.-]+`)

func redact(s string) string { return jwtRe.ReplaceAllString(s, "[redacted]") }

func (a *app) get(ctx context.Context, path string, out any) error {
	raw, err := a.do(ctx, "GET", path, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func parseCommit(raw string) *Commit {
	c := &Commit{}
	h, msg, _ := strings.Cut(raw, "\n\n")
	for _, l := range strings.Split(h, "\n") {
		k, v, _ := strings.Cut(l, " ")
		switch k {
		case "tree":
			c.Tree = v
		case "parent":
			c.Parents = append(c.Parents, v)
		case "author":
			if i := strings.LastIndex(v, "> "); i > 0 {
				c.Author = strings.TrimSpace(v[:strings.Index(v, "<")])
				c.Email = v[strings.Index(v, "<")+1 : i]
				f := strings.Fields(v[i+2:])
				if len(f) > 0 {
					n, _ := strconv.ParseInt(f[0], 10, 64)
					c.When = time.Unix(n, 0).UTC()
				}
			}
		}
	}
	c.Message = strings.TrimRight(msg, "\n")
	c.Subject, _, _ = strings.Cut(c.Message, "\n")
	return c
}

func (a *app) putWalk(commits []struct{ Type, Data string }) []*Commit {
	var out []*Commit
	for _, w := range commits {
		d, err := base64.StdEncoding.DecodeString(w.Data)
		if err != nil {
			continue
		}
		h := sha1.New()
		fmt.Fprintf(h, "commit %d\x00", len(d))
		h.Write(d)
		c := parseCommit(string(d))
		c.Sha = fmt.Sprintf("%x", h.Sum(nil))
		a.mu.Lock()
		a.commits[c.Sha] = c
		a.mu.Unlock()
		out = append(out, c)
	}
	return out
}

func (a *app) walk(ctx context.Context, sha string, limit int) ([]*Commit, error) {
	var r struct{ Commits []struct{ Type, Data string } }
	if err := a.get(ctx, fmt.Sprintf("/v1/vcs/commit-walk/%s?limit=%d", sha, limit), &r); err != nil {
		return nil, err
	}
	return a.putWalk(r.Commits), nil
}

func (a *app) commit(ctx context.Context, sha string) (*Commit, error) {
	a.mu.Lock()
	c := a.commits[sha]
	a.mu.Unlock()
	if c != nil {
		return c, nil
	}
	if _, err := a.walk(ctx, sha, 1); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if c = a.commits[sha]; c == nil {
		return nil, &apiErr{404, "vcs_not_found", "commit " + sha}
	}
	return c, nil
}

func (a *app) putTrees(raw []byte) error {
	var r struct {
		Trees []struct {
			Sha     string
			Entries []struct {
				Name, Mode, Sha string
				Size            *int64
			}
		}
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range r.Trees {
		es := make([]Entry, 0, len(t.Entries))
		for _, e := range t.Entries {
			n, _ := base64.StdEncoding.DecodeString(e.Name)
			en := Entry{Name: string(n), Mode: e.Mode, Sha: e.Sha}
			if e.Size != nil {
				en.Size, en.HasSize = *e.Size, true
			}
			es = append(es, en)
		}
		a.trees[t.Sha] = es
	}
	return nil
}

func (a *app) tree(ctx context.Context, sha string) ([]Entry, error) {
	a.mu.Lock()
	t, ok := a.trees[sha]
	a.mu.Unlock()
	if ok {
		return t, nil
	}
	raw, err := a.do(ctx, "GET", "/v1/vcs/trees/"+sha+"?max_entries=1", nil)
	if err != nil {
		return nil, err
	}
	if err := a.putTrees(raw); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.trees[sha], nil
}

func (a *app) bulkTree(ctx context.Context, sha string) {
	a.mu.Lock()
	_, ok := a.trees[sha]
	a.mu.Unlock()
	if ok {
		return
	}
	if raw, err := a.do(ctx, "GET", "/v1/vcs/trees/"+sha+"?max_entries=1048576", nil); err == nil {
		a.putTrees(raw)
	}
}

func (a *app) blob(ctx context.Context, sha string) ([]byte, error) {
	a.mu.Lock()
	b, ok := a.blobs[sha]
	a.mu.Unlock()
	if ok {
		return b, nil
	}
	b, err := a.do(ctx, "GET", "/v1/vcs/blobs/"+sha, nil)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.blobs[sha] = b
	a.mu.Unlock()
	return b, nil
}

func (a *app) getRefs(ctx context.Context) ([]Ref, error) {
	a.mu.Lock()
	if time.Since(a.refsAt) < 3*time.Second && a.refs != nil {
		r := a.refs
		a.mu.Unlock()
		return r, nil
	}
	a.mu.Unlock()
	var r struct {
		Refs []struct{ Name, Commit string }
	}
	if err := a.get(ctx, "/v1/vcs/refs", &r); err != nil {
		return nil, err
	}
	var out []Ref
	for _, x := range r.Refs {
		rf := Ref{Name: x.Name, Commit: x.Commit}
		if strings.HasPrefix(x.Name, "refs/tags/") {
			rf.Tag, rf.Short = true, strings.TrimPrefix(x.Name, "refs/tags/")
		} else {
			rf.Short = strings.TrimPrefix(x.Name, "refs/heads/")
		}
		out = append(out, rf)
	}
	a.mu.Lock()
	a.refs, a.refsAt = out, time.Now()
	a.mu.Unlock()
	return out, nil
}

// position returns the position of sha on ref, or 0 when the ref does not number it.
func (a *app) position(ctx context.Context, sha, ref string) int {
	var r struct{ N int }
	if err := a.get(ctx, "/v1/repos/"+a.repoPath()+"/commits/"+sha+"/position?ref="+ref, &r); err != nil {
		return 0
	}
	return r.N
}

func (a *app) atPosition(ctx context.Context, ref string, n int) (string, error) {
	var r struct{ Sha string }
	err := a.get(ctx, fmt.Sprintf("/v1/repos/%s/positions/%s/%d", a.repoPath(), ref, n), &r)
	return r.Sha, err
}

var (
	hexRe = regexp.MustCompile(`^[0-9a-f]{4,40}$`)
	atRe  = regexp.MustCompile(`^(.+)@(\d+)$`)
)

type Rev struct {
	Sha, Ref, Text string
	Pos            int
}

func (a *app) findRef(ctx context.Context, name string) (Ref, bool) {
	refs, err := a.getRefs(ctx)
	if err != nil {
		return Ref{}, false
	}
	for _, r := range refs {
		if r.Name == name || r.Short == name {
			return r, true
		}
	}
	return Ref{}, false
}

// resolve turns text into a commit: ref name, ref@N, full or short sha. A non-nil error with ok=false means "not this form".
func (a *app) resolve(ctx context.Context, text string, allowShort bool) (*Rev, bool) {
	if m := atRe.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[2])
		if r, ok := a.findRef(ctx, m[1]); ok {
			if sha, err := a.atPosition(ctx, r.Short, n); err == nil {
				return &Rev{Sha: sha, Ref: r.Short, Pos: n, Text: text}, true
			}
		}
		return nil, false
	}
	if r, ok := a.findRef(ctx, text); ok {
		return &Rev{Sha: r.Commit, Ref: r.Short, Text: text}, true
	}
	if len(text) == 40 && hexRe.MatchString(text) {
		return &Rev{Sha: text, Text: text}, true
	}
	if allowShort && hexRe.MatchString(text) {
		if r, ok := a.findRef(ctx, defaultRef); ok {
			cs, err := a.walk(ctx, r.Commit, 2000)
			if err == nil {
				for _, c := range cs {
					if strings.HasPrefix(c.Sha, text) {
						return &Rev{Sha: c.Sha, Text: text}, true
					}
				}
			}
		}
	}
	return nil, false
}

const defaultRef = "main"
