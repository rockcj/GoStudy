package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"ginchat/models"
)

// GetUserList 是 HTTP 层的入口：负责解析请求、返回 JSON。
// 真正的数据库查询在 models.GetUserList() 里。
func GetUserList(c *gin.Context) {
	users := models.GetUserList()
	c.JSON(http.StatusOK, users)
}
