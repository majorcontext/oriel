package main

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"net/url"
	pathpkg "path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

var readmeNames = []string{"README.md", "readme.md", "Readme.md", "README.markdown", "README"}

func (a *app) findReadme(es []Entry) (Entry, bool) {
	for _, want := range readmeNames {
		for _, e := range es {
			if !e.IsDir() && e.Name == want {
				return e, true
			}
		}
	}
	return Entry{}, false
}

// readme renders the README of a directory listing, or returns "" when it has none.
func (a *app) readme(ctx context.Context, es []Entry, dir, revText string) (string, template.HTML) {
	e, ok := a.findReadme(es)
	if !ok {
		return "", ""
	}
	b, err := a.blob(ctx, e.Sha)
	if err != nil || len(b) > maxDiffBlob {
		return "", ""
	}
	if !strings.HasSuffix(strings.ToLower(e.Name), ".md") && !strings.HasSuffix(strings.ToLower(e.Name), ".markdown") {
		return e.Name, template.HTML("<pre>" + template.HTMLEscapeString(string(b)) + "</pre>")
	}
	return e.Name, renderMarkdown(b, dir, revText)
}

func renderMarkdown(src []byte, dir, revText string) template.HTML {
	doc := md.Parser().Parse(text.NewReader(src))
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			v.Destination = []byte(rewrite(string(v.Destination), dir, "/+/"+revText))
		case *ast.Image:
			v.Destination = []byte(rewrite(string(v.Destination), dir, "/+raw/"+revText))
		}
		return ast.WalkContinue, nil
	})
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return template.HTML("<pre>" + template.HTMLEscapeString(string(src)) + "</pre>")
	}
	return template.HTML(buf.String())
}

// rewrite points a relative link of a file in dir at the viewer; absolute URLs and anchors stay.
func rewrite(dest, dir, base string) string {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return dest
	}
	if u, err := url.Parse(dest); err != nil || u.Scheme != "" || u.Host != "" {
		return dest
	}
	frag := ""
	if i := strings.IndexAny(dest, "#?"); i >= 0 {
		dest, frag = dest[:i], dest[i:]
	}
	p := pathpkg.Clean(pathpkg.Join("/", dir, dest))
	if strings.HasSuffix(dest, "/") && p != "/" {
		p += "/"
	}
	return base + p + frag
}

var rawTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml", ".ico": "image/x-icon",
}

// hRaw serves the bytes of an image file for a README. Other types are refused.
func (a *app) hRaw(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rest := strings.TrimPrefix(r.URL.Path, "/+raw/")
	rv, p, ok := a.revAndPath(ctx, rest)
	if !ok || p == "" {
		http.NotFound(w, r)
		return
	}
	ct, ok := rawTypes[strings.ToLower(pathpkg.Ext(p))]
	if !ok {
		http.Error(w, "only images are served raw", http.StatusUnsupportedMediaType)
		return
	}
	c, err := a.commit(ctx, rv.Sha)
	if err != nil {
		http.Error(w, redact(err.Error()), http.StatusBadGateway)
		return
	}
	sha := c.Tree
	for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
		es, err := a.tree(ctx, sha)
		if err != nil {
			http.Error(w, redact(err.Error()), http.StatusBadGateway)
			return
		}
		found := false
		for _, e := range es {
			if e.Name == seg {
				sha, found = e.Sha, true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
	}
	b, err := a.blob(ctx, sha)
	if err != nil {
		http.Error(w, redact(err.Error()), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Write(b)
}
