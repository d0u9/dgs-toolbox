package webfile

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"dgs-toolbox/internal/filebrowse"
	"dgs-toolbox/internal/webui"
)

func (o Options) preview(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	kind := filebrowse.PreviewKind(path)
	if kind == "" {
		webui.WriteError(w, http.StatusUnsupportedMediaType, errors.New("no preview for this kind of file"))
		return
	}
	file, err := o.openPreview(r, path)
	if err != nil {
		webui.WriteError(w, statusFor(err), err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		webui.WriteError(w, http.StatusBadRequest, errors.New("not a file"))
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if kind == filebrowse.PreviewText {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.Copy(w, io.LimitReader(file, filebrowse.PreviewTextLimit))
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (o Options) openPreview(r *http.Request, path string) (*os.File, error) {
	if !o.RemotePreviewWithinRoot || webui.LocalClient(r) {
		return os.Open(path)
	}
	rootPath, err := filepath.Abs(o.Root)
	if err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(rootPath, absolute)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, errPreviewOutsideRoot
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(relative)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errPreviewOutsideRoot
	}
	return file, err
}

var errPreviewOutsideRoot = errors.Join(fs.ErrPermission, errors.New("this file cannot be previewed from outside the machine"))
