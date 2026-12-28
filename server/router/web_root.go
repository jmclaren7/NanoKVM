package router

import (
	"path"

	"github.com/gin-gonic/contrib/static"
)

// webRoot serves the files of the web UI. A directory is answered with its
// index.html, or with a 404 if it has none: its content is never listed.
type webRoot struct {
	static.ServeFileSystem
}

func newWebRoot(dir string) webRoot {
	return webRoot{static.LocalFile(dir, false)}
}

// Exists adds the directories with an index.html. With listings off, LocalFile
// leaves out every directory, "/" included.
func (w webRoot) Exists(prefix, name string) bool {
	return w.ServeFileSystem.Exists(prefix, name) ||
		w.ServeFileSystem.Exists(prefix, path.Join(name, "index.html"))
}
