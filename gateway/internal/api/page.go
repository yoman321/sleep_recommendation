package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The built web page (plans/public-web.md, D1), served on the API's own
// origin when WEB_DIR is set. It needs no token: anyone may load the sign-in
// page, and the files hold no user data.

// Page is the built web page, read into memory once by LoadPage, so no
// request touches the disk.
type Page struct {
	index  []byte
	assets map[string]pageFile // by file name in assets/
}

type pageFile struct {
	body  []byte
	ctype string
}

// assetTypes are the only kinds of file a build may hold besides index.html.
// Fixed here: the container has no mime table.
var assetTypes = map[string]string{
	".js":  "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8",
}

const (
	pageType = "text/html; charset=utf-8"
	// contentPolicy lets the page run only its own script and style files and
	// call only its own origin. img-src is for the browser's favicon request.
	contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	// assetCache: a build puts a hash in each asset's name, so a name's bytes never change.
	assetCache = "public, max-age=31536000, immutable"
)

// LoadPage reads a build (web/dist) from dir: index.html and assets/. An
// empty dir means no page: nil, nil. Dotfiles in assets/ are skipped;
// anything else there that is not a plain .js or .css file is an error, so a
// wrong folder is never served.
func LoadPage(dir string) (*Page, error) {
	if dir == "" {
		return nil, nil
	}
	index, err := readRegular(filepath.Join(dir, "index.html"))
	if err != nil {
		return nil, err
	}
	folder := filepath.Join(dir, "assets")
	// ReadDir follows a link, so the folder itself is checked first.
	if fi, err := os.Lstat(folder); err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, fmt.Errorf("%s: not a plain folder", folder)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	p := &Page{index: index, assets: map[string]pageFile{}}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		name := filepath.Join(folder, e.Name())
		ctype, ok := assetTypes[filepath.Ext(name)]
		if !ok {
			return nil, fmt.Errorf("%s: not a .js or .css file", name)
		}
		body, err := readRegular(name)
		if err != nil {
			return nil, err
		}
		p.assets[e.Name()] = pageFile{body: body, ctype: ctype}
	}
	if len(p.assets) == 0 {
		return nil, fmt.Errorf("%s: no .js or .css file", folder)
	}
	return p, nil
}

// readRegular reads a plain file, never through a symlink.
func readRegular(name string) ([]byte, error) {
	fi, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, &os.PathError{Op: "read", Path: name, Err: errors.New("not a plain file")}
	}
	return os.ReadFile(name)
}

// mountPage serves the page when there is one. Everything else, an unknown
// asset included, stays the JSON 404: the page's own routes are in the hash.
func (s *Server) mountPage() {
	p := s.cfg.Page
	if p == nil {
		return
	}
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		writePage(w, pageFile{body: p.index, ctype: pageType}) // no-store, from withEdge: a deploy shows at once
	})
	s.mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
		f, ok := p.assets[r.PathValue("file")]
		if !ok {
			noRoute(w, r)
			return
		}
		w.Header().Set("Cache-Control", assetCache)
		writePage(w, f)
	})
}

// writePage replaces withEdge's CSP, which blocks every page, with the page's.
func writePage(w http.ResponseWriter, f pageFile) {
	h := w.Header()
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("Content-Type", f.ctype)
	h.Set("Content-Length", strconv.Itoa(len(f.body)))
	_, _ = w.Write(f.body)
}
