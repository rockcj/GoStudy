package router

import (
	"github.com/gin-gonic/gin"
	"ginchat/service"
)

func Init() *gin.Engine {
	// 注意 r.Use 只对“之后注册”的路由生效，所以中间件必须写在路由前面。
	gin.SetMode(gin.DebugMode) //debug模式打印路由表
	r := gin.Default()         //gin.New() 是空的引擎；gin.Default() = New() + Logger + Recovery。
	//以上那些都属于中间件

	r.GET("/ping", service.Ping)

	r.GET("/user/:id", service.GetUserById)

	r.GET("/search", service.Search)

	r.GET("/userlist", service.GetUserList)

	return r
}
