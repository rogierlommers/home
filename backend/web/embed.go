// Package web delivers the frontend build without rendering dashboard templates.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Build frontend/ before compiling Go. The generated bundle is not source code.
//
//go:embed dist
var files embed.FS

func Register(router gin.IRouter) {
	root, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	server := http.FileServer(http.FS(root))
	index := func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		server.ServeHTTP(c.Writer, c.Request)
	}
	router.GET("/", index)
	router.HEAD("/", index)
	router.GET("/favicon.svg", index)
	asset := func(c *gin.Context) {
		name := "assets/" + strings.TrimPrefix(c.Param("filepath"), "/")
		info, err := fs.Stat(root, name)
		if !fs.ValidPath(name) || err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		server.ServeHTTP(c.Writer, c.Request)
	}
	router.GET("/assets/*filepath", asset)
	router.HEAD("/assets/*filepath", asset)
}
