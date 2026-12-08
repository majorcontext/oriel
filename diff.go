package main

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"sync"
)

type Change struct {
	Path, Status     string // A, M, D
	Old, New         string // blob shas
	OldMode, NewMode string
	Lines            []DLine
	Note             string
}

type DLine struct {
	Kind         byte // ' ', '+', '-', '@'
	Text         string
	OldNo, NewNo int
}

func (a *app) allFiles(ctx context.Context, sha, prefix string, fn func(path string, e Entry)) {
	es, err := a.tree(ctx, sha)
	if err != nil {
		return
	}
	for _, e := range es {
		if e.IsDir() {
			a.allFiles(ctx, e.Sha, prefix+e.Name+"/", fn)
		} else {
			fn(prefix+e.Name, e)
		}
	}
}

func (a *app) diffTrees(ctx context.Context, oldT, newT, prefix string, out *[]*Change) {
	var oe, ne []Entry
	if oldT != "" {
		oe, _ = a.tree(ctx, oldT)
	}
	if newT != "" {
		ne, _ = a.tree(ctx, newT)
	}
	om, nm := map[string]Entry{}, map[string]Entry{}
	names := map[string]bool{}
	for _, e := range oe {
		om[e.Name], names[e.Name] = e, true
	}
	for _, e := range ne {
		nm[e.Name], names[e.Name] = e, true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		o, hasO := om[n]
		w, hasN := nm[n]
		if hasO && hasN && o.Sha == w.Sha && o.Mode == w.Mode {
			continue
		}
		p := prefix + n
		switch {
		case hasO && hasN && o.IsDir() && w.IsDir():
			a.diffTrees(ctx, o.Sha, w.Sha, p+"/", out)
		default:
			if hasO {
				if o.IsDir() {
					a.allFiles(ctx, o.Sha, p+"/", func(fp string, e Entry) {
						*out = append(*out, &Change{Path: fp, Status: "D", Old: e.Sha, OldMode: e.Mode})
					})
				} else if !(hasN && !w.IsDir()) {
					*out = append(*out, &Change{Path: p, Status: "D", Old: o.Sha, OldMode: o.Mode})
				}
			}
			if hasN {
				if w.IsDir() {
					a.allFiles(ctx, w.Sha, p+"/", func(fp string, e Entry) {
						*out = append(*out, &Change{Path: fp, Status: "A", New: e.Sha, NewMode: e.Mode})
					})
				} else if hasO && !o.IsDir() {
					*out = append(*out, &Change{Path: p, Status: "M", Old: o.Sha, New: w.Sha, OldMode: o.Mode, NewMode: w.Mode})
				} else {
					*out = append(*out, &Change{Path: p, Status: "A", New: w.Sha, NewMode: w.Mode})
				}
			}
		}
	}
}

const maxDiffBlob = 1 << 20
const maxDiffFiles = 60

func (a *app) commitDiff(ctx context.Context, c *Commit) []*Change {
	oldT := ""
	if len(c.Parents) > 0 {
		if p, err := a.commit(ctx, c.Parents[0]); err == nil {
			oldT = p.Tree
			a.bulkTree(ctx, oldT)
		}
	}
	a.bulkTree(ctx, c.Tree)
	var ch []*Change
	a.diffTrees(ctx, oldT, c.Tree, "", &ch)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, x := range ch {
		if i >= maxDiffFiles {
			x.Note = "not shown (only the first " + itoa(maxDiffFiles) + " files are diffed)"
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			a.fillDiff(ctx, x)
		}()
	}
	wg.Wait()
	return ch
}

func (a *app) fillDiff(ctx context.Context, x *Change) {
	if x.OldMode == "160000" || x.NewMode == "160000" {
		x.Note = "submodule"
		return
	}
	var ob, nb []byte
	var err error
	if x.Old != "" {
		if ob, err = a.blob(ctx, x.Old); err != nil {
			x.Note = "blob unavailable"
			return
		}
	}
	if x.New != "" {
		if nb, err = a.blob(ctx, x.New); err != nil {
			x.Note = "blob unavailable"
			return
		}
	}
	if len(ob) > maxDiffBlob || len(nb) > maxDiffBlob {
		x.Note = "file over 1 MiB, not diffed"
		return
	}
	if bytes.IndexByte(ob, 0) >= 0 || bytes.IndexByte(nb, 0) >= 0 {
		x.Note = "binary file"
		return
	}
	x.Lines, x.Note = unified(splitLines(ob), splitLines(nb), 3)
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.TrimSuffix(string(b), "\n")
	return strings.Split(s, "\n")
}

type op struct {
	kind byte
	o, n int
}

// lcsOps computes an edit script by trimming the common ends and running an LCS table over the middle.
func lcsOps(a, b []string) ([]op, bool) {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	am, bm := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(am)*len(bm) > 6_000_000 {
		return nil, false
	}
	w := len(bm) + 1
	t := make([]int32, (len(am)+1)*w)
	for i := len(am) - 1; i >= 0; i-- {
		for j := len(bm) - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				t[i*w+j] = t[(i+1)*w+j+1] + 1
			} else {
				t[i*w+j] = max(t[(i+1)*w+j], t[i*w+j+1])
			}
		}
	}
	var ops []op
	for i := 0; i < pre; i++ {
		ops = append(ops, op{' ', i, i})
	}
	i, j := 0, 0
	for i < len(am) || j < len(bm) {
		switch {
		case i < len(am) && j < len(bm) && am[i] == bm[j]:
			ops = append(ops, op{' ', pre + i, pre + j})
			i++
			j++
		case i < len(am) && (j == len(bm) || t[(i+1)*w+j] >= t[i*w+j+1]):
			ops = append(ops, op{'-', pre + i, -1})
			i++
		default:
			ops = append(ops, op{'+', -1, pre + j})
			j++
		}
	}
	for k := 0; k < suf; k++ {
		ops = append(ops, op{' ', len(a) - suf + k, len(b) - suf + k})
	}
	return ops, true
}

func unified(a, b []string, ctxN int) ([]DLine, string) {
	ops, ok := lcsOps(a, b)
	if !ok {
		return nil, "change too large to diff here"
	}
	keep := make([]bool, len(ops))
	for i, o := range ops {
		if o.kind != ' ' {
			for k := max(0, i-ctxN); k <= min(len(ops)-1, i+ctxN); k++ {
				keep[k] = true
			}
		}
	}
	var out []DLine
	gap := false
	for i, o := range ops {
		if !keep[i] {
			gap = true
			continue
		}
		if gap && len(out) > 0 {
			out = append(out, DLine{Kind: '@', Text: "..."})
		}
		gap = false
		d := DLine{Kind: o.kind, OldNo: o.o + 1, NewNo: o.n + 1}
		switch o.kind {
		case '-':
			d.Text, d.NewNo = a[o.o], 0
		case '+':
			d.Text, d.OldNo = b[o.n], 0
		default:
			d.Text = b[o.n]
		}
		out = append(out, d)
	}
	return out, ""
}
