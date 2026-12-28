package mid

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ComposeOnly 只接受 Compose 服务名作为 Host，避免剖析和 runtime 指标暴露到宿主机端口。
func ComposeOnly(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		host := c.Request.Host
		if host == service || strings.HasPrefix(host, service+":") {
			c.Next()
			return
		}
		c.AbortWithStatus(http.StatusNotFound)
	}
}
