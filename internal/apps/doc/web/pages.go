package web

import (
	"dgs-toolbox/internal/logging"
	"dgs-toolbox/internal/webui"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"

	"dgs-toolbox/internal/doc/pagecache"
	"dgs-toolbox/internal/doc/pdfpage"
	"dgs-toolbox/internal/doc/scanmeta"
	"dgs-toolbox/internal/doc/thumb"
	"dgs-toolbox/internal/doc/tree"
)

// A scanned PDF is shown as pictures of its pages rather than in the
// browser's PDF viewer: a 300 dpi scan redrawn by the viewer on every scroll
// stutters, where a 1600 px JPEG scrolls like any image. The picture is the
// page's own embedded scan, as thumb draws it, so nothing is rasterised
// and no C library is compiled in. A page that is not a scan — a PDF made on
// a computer — has no scan, and is drawn by pdfpage instead, which
// compiles PDFKit in on macOS; only where that is not compiled in
// does the page fall back to the viewer.

// pictures keeps drawn pages for the life of the process, the newest
// maxPictures of them, and every one on disk in store, so a page is drawn
// once per machine.
type pictures struct {
	logger *slog.Logger
	store  pagecache.Store
	mu     sync.Mutex
	order  []string
	jpegs  map[string][]byte
	// open is the last PDF parsed for paging, so the pages of one document
	// asked for together parse it once. scanmeta.Pages is not safe for
	// concurrent use, so it is only touched under mu.
	openDigest string
	open       *scanmeta.Pages
}

const maxPictures = 96

// The sizes a page is drawn at, by the name a request gives.
const (
	// sizeThumb is the strip of pages beside the preview: thumb.GridSize.
	sizeThumb = "thumb"
	// sizePage is the page as first shown: thumb.PreviewSize.
	sizePage = "page"
	// sizeLarge is for a page zoomed past sizePage: largeSize on the long
	// side, or the scan's own size when that is smaller.
	sizeLarge = "large"
)

// largeSize is enough for a 300 dpi A4 scan at its own resolution.
const largeSize = 3600

func newPictures(store pagecache.Store, logger *slog.Logger) *pictures {
	return &pictures{logger: logger, store: store, jpegs: map[string][]byte{}}
}

// longSides are the pixels of a drawn page's longer side, by size.
var longSides = map[string]int{sizeThumb: thumb.GridSize, sizePage: thumb.PreviewSize, sizeLarge: largeSize}

// noScan says the page has no embedded scan to show.
func noScan(err error) bool {
	return errors.Is(err, scanmeta.ErrNoPageImage)
}

// look is a page as kept on disk, or else page, or, for a page with no
// scan where drawing is compiled in, the page drawn; what it answers is
// kept on disk for next time. A disk that cannot keep it costs a redraw.
func (p *pictures) look(path, digest string, n int, size string) ([]byte, error) {
	if jpeg, ok := p.store.Load(digest, n, size); ok {
		return jpeg, nil
	}
	jpeg, err := p.draw(path, digest, n, size)
	if err == nil {
		p.save(digest, n, size, jpeg)
	}
	return jpeg, err
}

// draw is page, or, for a page with no scan where drawing is compiled in,
// the page drawn.
func (p *pictures) draw(path, digest string, n int, size string) ([]byte, error) {
	jpeg, err := p.page(path, digest, n, size)
	if err == nil || !noScan(err) || !pdfpage.Available() {
		return jpeg, err
	}
	key := digest + "/" + strconv.Itoa(n) + "/" + size + "/drawn"
	p.mu.Lock()
	defer p.mu.Unlock()
	if jpeg, ok := p.jpegs[key]; ok {
		return jpeg, nil
	}
	drawn, err := pdfpage.Render(path, n, longSides[size], pdfpage.DefaultQuality)
	if err != nil {
		return nil, err
	}
	p.keep(key, drawn)
	return drawn, nil
}

// page is the JPEG of one page, counting from 1, at a size above.
func (p *pictures) page(path, digest string, n int, size string) ([]byte, error) {
	key := digest + "/" + strconv.Itoa(n) + "/" + size
	p.mu.Lock()
	defer p.mu.Unlock()
	if jpeg, ok := p.jpegs[key]; ok {
		return jpeg, nil
	}
	if p.openDigest != digest {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		pages, err := scanmeta.OpenPages(data)
		if err != nil {
			return nil, err
		}
		p.openDigest, p.open = digest, pages
	}
	picture, err := p.open.Page(n)
	if err != nil {
		return nil, err
	}
	if size == sizeLarge {
		large, err := thumb.RenderPictureAt(picture, largeSize)
		if err != nil {
			return nil, err
		}
		p.keep(key, large)
		return large, nil
	}
	// The two smaller sizes come together, the thumbnail drawn from the page.
	pair, err := thumb.RenderPicture(picture)
	if err != nil {
		return nil, err
	}
	base := digest + "/" + strconv.Itoa(n) + "/"
	p.keep(base+sizePage, pair.Preview)
	p.keep(base+sizeThumb, pair.Grid)
	if size == sizeThumb {
		return pair.Grid, nil
	}
	return pair.Preview, nil
}

// keep holds a drawn page, dropping the oldest past maxPictures. Callers
// hold mu.
func (p *pictures) keep(key string, jpeg []byte) {
	if _, ok := p.jpegs[key]; !ok {
		p.order = append(p.order, key)
	}
	p.jpegs[key] = jpeg
	if len(p.order) > maxPictures {
		delete(p.jpegs, p.order[0])
		p.order = p.order[1:]
	}
}

// count is the PDF's number of pages.
func (p *pictures) count(path, digest string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.openDigest != digest {
		data, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		pages, err := scanmeta.OpenPages(data)
		if err != nil {
			return 0, err
		}
		p.openDigest, p.open = digest, pages
	}
	return p.open.Count(), nil
}

// pages answers how many pages a PDF has, and the digest its pictures are
// asked for by, so a browser may keep them.
func (s server) pages(w http.ResponseWriter, r *http.Request) {
	path, err := s.pdfPath(r.Context(), r.URL.Query())
	if err != nil {
		webui.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	digest, err := tree.FileDigest(path)
	if err != nil {
		webui.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	// The first page is drawn now: it is wanted next anyway, and a first page
	// with no picture means a PDF made on a computer, which the viewer shows.
	count, err := s.pictures.count(path, digest)
	if err == nil {
		_, err = s.pictures.look(path, digest, 1, sizePage)
	}
	if err != nil {
		webui.WriteJSON(w, http.StatusOK, map[string]any{"count": 0, "digest": digest})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"count": count, "digest": digest})
}

// page is one page's picture. 204 says the page has none, and the viewer
// should be used instead.
func (s server) page(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	n, err := strconv.Atoi(query.Get("n"))
	if err != nil || n < 1 {
		http.Error(w, "page numbers count from 1", http.StatusBadRequest)
		return
	}
	path, err := s.pdfPath(r.Context(), query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	digest, err := tree.FileDigest(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	size := query.Get("size")
	switch size {
	case "":
		size = sizePage
	case sizePage, sizeThumb, sizeLarge:
	default:
		http.Error(w, "size is thumb, page or large", http.StatusBadRequest)
		return
	}
	jpeg, err := s.pictures.look(path, digest, n, size)
	if err != nil {
		if noScan(err) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// The request names the digest, so the picture never changes under it.
	if query.Get("v") == digest {
		w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	}
	_, _ = w.Write(jpeg)
}

func (p *pictures) save(digest string, n int, size string, jpeg []byte) {
	if p.store.Dir == "" {
		return
	}
	if err := p.store.Save(digest, n, size, jpeg); err != nil {
		logging.OrDiscard(p.logger).Warn("Picture cache save failed", "error", logging.SafeError(err))
	}
}
