package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"ginchat/models"
)

// GetUserList
// @Summary 所有用户
// @Tags 用户模块
// @Success 200 {string} json{"code","message"}
// @Router /user/getUserList [get]
// GetUserList 是 HTTP 层的入口：负责解析请求、返回 JSON。
// 真正的数据库查询在 models.GetUserList() 里。
func GetUserList(c *gin.Context) {
	users := models.GetUserList()
	c.JSON(http.StatusOK, users)
}
