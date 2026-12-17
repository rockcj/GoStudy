package router

import (
	"ginchat/service"

	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	docs "ginchat/docs"     
)

func Init() *gin.Engine {
	// 注意 r.Use 只对“之后注册”的路由生效，所以中间件必须写在路由前面。
	gin.SetMode(gin.DebugMode) //debug模式打印路由表
	r := gin.Default()         //gin.New() 是空的引擎；gin.Default() = New() + Logger + Recovery。
	//以上那些都属于中间件

	docs.SwaggerInfo.BasePath = ""
	r.GET("/swagger/*any",ginSwagger.WrapHandler(swaggerfiles.Handler))

	r.GET("/ping", service.Ping)

	r.GET("/user/:id", service.GetUserById)

	r.GET("/search", service.Search)

	r.GET("/userlist", service.GetUserList)  //获取用户列表

	return r
}
