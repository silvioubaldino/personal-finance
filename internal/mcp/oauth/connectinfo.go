package oauth

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) RegisterConnectInfo(r gin.IRoutes) {
	r.GET("/v2/mcp/connect-info", s.connectInfo)
}

func (s *Server) connectInfo(c *gin.Context) {
	if s.cfg.PublicBaseURL == "" {
		writeAPIError(c, http.StatusServiceUnavailable, "indisponível")
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{
		"mcp_url": s.cfg.Resource(),
		"directories": gin.H{
			"claude":  nullable(s.cfg.DirectoryURLClaude),
			"chatgpt": nullable(s.cfg.DirectoryURLChatGPT),
		},
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
