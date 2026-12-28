package server

import (
	"net/http/pprof"
	"runtime"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func registerProfile(r *gin.Engine) {
	runtime.SetMutexProfileFraction(5)
	runtime.SetBlockProfileRate(5)

	internal := mid.ComposeOnly("video-server")
	r.GET("/metrics", internal, gin.WrapH(promhttp.Handler()))

	debug := r.Group("/debug/pprof", internal)
	debug.GET("/profile", gin.WrapF(pprof.Profile))
	debug.GET("/allocs", gin.WrapH(pprof.Handler("allocs")))
	debug.GET("/block", gin.WrapH(pprof.Handler("block")))
	debug.GET("/goroutine", gin.WrapH(pprof.Handler("goroutine")))
	debug.GET("/mutex", gin.WrapH(pprof.Handler("mutex")))
}
