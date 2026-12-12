package httpmiddleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"syscall"

	"github.com/gin-gonic/gin"
)

// Recovery turns handler panics into 500 responses and logs them through
// logger. Like AccessLog it logs only the URL path, never the query string or
// headers, so API tokens cannot leak into the logs.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// net/http uses ErrAbortHandler to abort a response on purpose.
			if rec == http.ErrAbortHandler {
				panic(rec)
			}

			attrs := []slog.Attr{
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
			}

			// The client went away: nothing can be written back.
			if err, ok := rec.(error); ok && isBrokenConnection(err) {
				logger.LogAttrs(c.Request.Context(), slog.LevelWarn, "client connection lost",
					append(attrs, slog.Any("error", err))...)
				_ = c.Error(err)
				c.Abort()
				return
			}

			logger.LogAttrs(c.Request.Context(), slog.LevelError, "panic recovered",
				append(attrs,
					slog.String("panic", fmt.Sprint(rec)),
					slog.String("stack", string(debug.Stack())),
				)...)
			if c.Writer.Written() {
				c.Abort()
				return
			}
			c.AbortWithStatus(http.StatusInternalServerError)
		}()
		c.Next()
	}
}

func isBrokenConnection(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}
