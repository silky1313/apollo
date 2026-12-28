package mid

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS 在未配置来源时放行本地前端，避免开发环境必须写配置。
func CORS(allowedOrigins []string) gin.HandlerFunc {
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{"http://localhost:5173"}
	}
	return cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "Accept-Language", "traceparent", "tracestate"},
		ExposeHeaders:    []string{"Content-Length", "Content-Range", "Accept-Ranges", "apollo-trace-id"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}
