package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

const catalogURL = "https://sadaqah-e-jariyah.pages.dev/api/v1/files.json"

type file struct {
	Name, URL, Path, Branch, Section string
	Semester                         int
	Size                             int64
	Course                           struct {
		Codes []string
		Title string
	}
	fields []string
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sej-search/1.0 (+https://github.com/sid314/sej-search)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("server returned %s", resp.Status)
	}
	return resp, nil
}

func loadIndex(ctx context.Context, url, path string, ttl time.Duration, force bool) catalog {
	var cached []file
	if data, err := os.ReadFile(path); err == nil {
		cached, _ = parseIndex(data)
		if cached != nil && !force {
			if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < ttl {
				return catalog{files: cached, checked: info.ModTime()}
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	resp, err := get(ctx, url)
	if err != nil {
		return catalog{files: cached, err: err, checked: time.Now()}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return catalog{files: cached, err: err, checked: time.Now()}
	}
	files, err := parseIndex(data)
	if err != nil {
		return catalog{files: cached, err: err, checked: time.Now()}
	}
	if err := writeAtomic(path, data); err != nil {
		return catalog{files: files, err: fmt.Errorf("could not cache index: %w", err), checked: time.Now()}
	}
	return catalog{files: files, checked: time.Now()}
}

func parseIndex(raw []byte) ([]file, error) {
	var data struct{ Files []file }
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Files == nil {
		return nil, fmt.Errorf("index missing files")
	}
	for i := range data.Files {
		f := &data.Files[i]
		sem := ""
		if f.Semester > 0 {
			sem = fmt.Sprintf("sem%d semester %d", f.Semester, f.Semester)
		}
		for _, field := range []string{f.Name, strings.Join(f.Course.Codes, " "), f.Course.Title, f.Section, f.Branch, sem} {
			f.fields = append(f.fields, strings.ToLower(field))
		}
	}
	return data.Files, nil
}

// Prefer exact and contiguous hits. For abbreviations, reward compact subsequences.
func score(term, field string) int {
	if field == term {
		return 120
	}
	if strings.Contains(field, term) {
		return 90
	}
	var start, pos int
	for i, r := range term {
		n := strings.IndexRune(field[pos:], r)
		if n < 0 {
			return 0
		}
		if i == 0 {
			start = n
		}
		pos += n + len(string(r))
	}
	return max(1, 50-(pos-start-len(term)))
}

func search(files []file, query string) []int {
	var terms []string
	var filters []searchFilter
	for _, token := range strings.Fields(strings.ToLower(query)) {
		key, value, ok := strings.Cut(token, ":")
		if ok && slices.Contains(filterKeys, key) {
			if key == "ext" {
				value = strings.TrimPrefix(value, ".")
			}
			filters = append(filters, searchFilter{key, value})
		} else {
			terms = append(terms, token)
		}
	}
	ids := make([]int, 0, len(files))
	scores := make([]int, len(files))
nextFile:
	for i, f := range files {
		for _, filter := range filters {
			if !filter.matches(f) {
				continue nextFile
			}
		}
		for _, term := range terms {
			best := 0
			for j, field := range f.fields {
				if s := score(term, field); s > 0 {
					best = max(best, s+len(f.fields)-j)
				}
			}
			if best == 0 {
				continue nextFile
			}
			scores[i] += best
		}
		ids = append(ids, i)
	}
	if len(terms) > 0 {
		sort.SliceStable(ids, func(i, j int) bool { return scores[ids[i]] > scores[ids[j]] })
	}
	return ids
}

type counter struct {
	atomic.Int64
	expected atomic.Int64
}

func (c *counter) Write(p []byte) (int, error) { c.Add(int64(len(p))); return len(p), nil }

func download(ctx context.Context, f file, dir string, progress *counter, courseFilenames bool, digest io.Writer) (string, error) {
	name := filepath.Base(f.Name)
	if !filepath.IsLocal(name) || name == "." || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("invalid filename")
	}
	if courseFilenames {
		parts := append([]string{}, f.Course.Codes...)
		parts = append(parts, f.Course.Title)
		var prefix []string
		for _, part := range parts {
			part = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
					return ' '
				}
				return r
			}, part)
			if part = strings.Join(strings.Fields(part), "-"); part != "" {
				prefix = append(prefix, part)
			}
		}
		// Leave room for the original filename and collision suffix.
		label := strings.Join(prefix, "-")
		for i := range label {
			if i >= 240-len(name) {
				label = label[:i]
				break
			}
		}
		if label = strings.TrimRight(label, "-"); label != "" {
			name = label + "-" + name
		}
	}
	resp, err := get(ctx, f.URL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength >= 0 {
		progress.expected.Store(resp.ContentLength)
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".sej-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(io.MultiWriter(tmp, progress, digest), resp.Body)
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	// The archive index can list a different size from the file being served.
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		return "", fmt.Errorf("server advertised %d bytes, received %d", resp.ContentLength, n)
	}
	ext := filepath.Ext(name)
	for i := 0; ; i++ {
		dest := filepath.Join(dir, name)
		if i > 0 {
			dest = filepath.Join(dir, strings.TrimSuffix(name, ext)+"-"+strconv.Itoa(i)+ext)
		}
		// Publish only complete files, without replacing an existing download.
		err = os.Link(tmp.Name(), dest)
		if os.IsExist(err) {
			continue
		}
		return dest, err
	}
}
