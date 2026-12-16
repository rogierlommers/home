package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// processStart is set when the package loads, which is effectively when the server process started.
var processStart = time.Now()

type uptimeResponse struct {
	StartedAt     time.Time `json:"started_at"`
	UptimeSeconds int64     `json:"uptime_seconds"`
}

// uptime godoc
// @Summary Server uptime
// @Description When the server process started and how long it has been running. Clients should count from uptime_seconds rather than started_at so their own clock skew does not matter.
// @Tags health
// @Produce json
// @Success 200 {object} uptimeResponse
// @Router /api/uptime [get]
func (h handlers) uptime(c *gin.Context) {
	c.JSON(http.StatusOK, uptimeResponse{
		StartedAt:     processStart.UTC(),
		UptimeSeconds: int64(time.Since(processStart).Seconds()),
	})
}
