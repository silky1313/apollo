package mid

import (
	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
)

const localizerKey = "apollo.localizer"

// I18n 按 ?lang= 优先、其次 Accept-Language 选择本次请求的语言。
func I18n() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(localizerKey, i18n.New(c.Query("lang"), c.GetHeader("Accept-Language")))
		c.Next()
	}
}

func Localizer(c *gin.Context) *i18n.Localizer {
	if v, ok := c.Get(localizerKey); ok {
		return v.(*i18n.Localizer)
	}
	return i18n.New(c.GetHeader("Accept-Language"))
}
