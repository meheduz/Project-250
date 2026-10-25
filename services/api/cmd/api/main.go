package main

import (
	"campusflow/services/api/internal/config"
	httpapi "campusflow/services/api/internal/http"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.FromEnvironment()
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.GET("/health", httpapi.Health)
	_ = router.Run(cfg.HTTPAddr)
}
