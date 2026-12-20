package httpapi

import (
	"home/internal/config"
	"home/internal/service"

	"github.com/gin-gonic/gin"
)

type handlers struct {
	svc *service.Service
	cfg config.Config
}

type apiErrorResponse struct {
	Error string `json:"error"`
}

// RegisterPublic registers public JSON API routes.
func RegisterPublic(router gin.IRouter, svc *service.Service, cfg config.Config) {
	h := handlers{svc: svc, cfg: cfg}

	router.GET("/api/health", h.health)
	router.GET("/api/reading-list/bookmarklet-input", h.readingListBookmarkletForm)
	router.POST("/api/reading-list/bookmarklet-input", h.saveReadingListItemFromBookmarklet)
	router.GET("/api/reading-list/rss", h.getReadingListRSS)
}

// Register registers JSON API routes.
func Register(router gin.IRouter, svc *service.Service, cfg config.Config) {
	h := handlers{svc: svc, cfg: cfg}

	router.GET("/openapi.yaml", h.openapiSpec)

	api := router.Group("/api")
	api.GET("/uptime", h.uptime)
	api.POST("/mail/send", h.sendMail)
	api.POST("/storage/upload", h.uploadStorageFile)
	api.POST("/storage/uploads", h.uploadStorageFiles)
	api.GET("/storage/files", h.listStorageFiles)
	api.GET("/storage/files/:filename", h.downloadStorageFile)
	// Outside /storage/files/* so the public-download ingress bypass cannot expose history.
	api.GET("/storage/downloads", h.listStorageDownloads)

	api.GET("/categories", h.listCategories)
	api.POST("/categories", h.createCategory)
	api.DELETE("/categories/:id", h.deleteCategory)

	api.GET("/bookmarks", h.listBookmarks)
	api.GET("/bookmark-csv", h.getBookmarkCSV)
	api.PUT("/bookmark-csv", h.saveBookmarkCSV)
	api.POST("/bookmarks", h.createBookmark)
	api.PATCH("/bookmarks/:id", h.updateBookmark)
	api.PATCH("/bookmarks/:id/hidden", h.toggleBookmarkHidden)
	api.PATCH("/bookmarks/reorder", h.reorderBookmarks)
	api.DELETE("/bookmarks/:id", h.deleteBookmark)

	api.POST("/reading-list/items", h.addReadingListItem)
	api.GET("/reading-list/items", h.listReadingListItems)
	api.GET("/incident-manager", h.getIncidentManagerOverview)

	api.GET("/services", h.listServices)
	api.GET("/services/stats", h.listServiceStats)
	api.GET("/services/:id/logs", h.getServiceLogs)
}

func (h handlers) openapiSpec(c *gin.Context) {
	c.File("swagger-docs/swagger.yaml")
}
