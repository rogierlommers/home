package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	raycastSourceBookmark = "bookmark"
	raycastSourceCSV      = "csv"
	uncategorizedName     = "Uncategorized"
)

type raycastBookmarkItemResponse struct {
	// ID is stable per bookmark ("bookmark:<id>" or "csv:<hash>") so Raycast can rank by frecency.
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
	Source   string `json:"source" enums:"bookmark,csv"`
	Hidden   bool   `json:"hidden"`
}

type raycastBookmarksResponse struct {
	Items      []raycastBookmarkItemResponse `json:"items"`
	CSVSkipped []bookmarkCSVSkip             `json:"csv_skipped"`
}

// listExternalBookmarksRaycast godoc
// @Summary List bookmarks for the Raycast extension using an API token
// @Description All category bookmarks, hidden ones included (flagged with hidden), in dashboard order, followed by the additional CSV links. Malformed CSV rows are skipped and listed in csv_skipped instead of hiding later rows.
// @Tags external
// @Produce json
// @Security ExternalBearerAuth
// @Success 200 {object} raycastBookmarksResponse
// @Failure 401 {object} apiErrorResponse
// @Failure 500 {object} apiErrorResponse
// @Failure 503 {object} apiErrorResponse
// @Router /api/external/bookmarks/raycast [get]
func (h handlers) listExternalBookmarksRaycast(c *gin.Context) {
	ctx := c.Request.Context()
	// Raycast is a launcher: hidden only affects the dashboard, so always list everything.
	bookmarks, err := h.svc.ListBookmarks(ctx, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apiErrorResponse{Error: "failed to list bookmarks"})
		return
	}
	categories, err := h.svc.ListCategories(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apiErrorResponse{Error: "failed to list categories"})
		return
	}
	content, err := h.svc.GetBookmarkCSV(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apiErrorResponse{Error: "failed to get bookmark CSV"})
		return
	}

	categoryNames := make(map[int64]string, len(categories))
	for _, cat := range categories {
		categoryNames[cat.ID] = cat.Name
	}

	entries, skipped := parseBookmarkCSV(content)
	items := make([]raycastBookmarkItemResponse, 0, len(bookmarks)+len(entries))
	for _, b := range bookmarks {
		title := strings.TrimSpace(b.Title)
		if title == "" {
			title = b.URL
		}
		category := uncategorizedName
		if name, ok := categoryNames[b.CategoryID]; ok {
			category = name
		}
		items = append(items, raycastBookmarkItemResponse{
			ID:       "bookmark:" + strconv.FormatInt(b.ID, 10),
			Title:    title,
			URL:      b.URL,
			Category: category,
			Source:   raycastSourceBookmark,
			Hidden:   b.Hidden,
		})
	}
	for _, e := range entries {
		title := e.Name
		if title == "" {
			title = e.URL
		}
		items = append(items, raycastBookmarkItemResponse{
			ID:     "csv:" + e.UID(),
			Title:  title,
			URL:    e.URL,
			Source: raycastSourceCSV,
		})
	}

	c.JSON(http.StatusOK, raycastBookmarksResponse{Items: items, CSVSkipped: skipped})
}
