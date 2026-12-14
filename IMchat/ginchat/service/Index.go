package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func Ping(c *gin.Context) {
	// gin.H 就是 map[string]any 的别名，写起来短而已。
	c.JSON(http.StatusOK, gin.H{"message": "pong"})
}

func GetUserById(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"id": c.Param("id")})
}

func Search(c *gin.Context) {
	kw := c.DefaultQuery("kw", "")
	page := c.DefaultQuery("page", "1")
	c.JSON(http.StatusOK, gin.H{"kw": kw, "page": page})
}
