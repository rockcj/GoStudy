package main

// ============================================================================
// Gin 系统笔记（可运行）
//
// 目录
//   1. Gin 到底是什么（它不做什么）
//   2. 路由：基数树为什么快
//   3. Context：为什么被池化，为什么不能跨 goroutine
//   4. 中间件：洋葱模型、Next 与 Abort
//   5. 参数绑定与校验
//   6. 响应
//   7. 生产配置：模式、代理信任、超时、优雅关闭
//   8. 面试题
// ============================================================================

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

// 请求结构体：json tag 决定反序列化字段名，binding tag 由 validator 校验。
type LoginReq struct {
	Name string `json:"name" binding:"required,min=2,max=16"`
	Age  int    `json:"age" binding:"gte=0,lte=150"`
}

func main() {
	// ========================================================================
	// 1. Gin 是什么
	// ------------------------------------------------------------------------
	// Gin = net/http 之上的一层“路由 + 中间件 + 上下文”。
	// 它没有自己的网络层：gin.Engine 实现了 http.Handler 接口，
	// 最终仍然由 net/http 的 Server 接收连接、解析 HTTP。
	// 所以 gin 能做的优化，本质是“在 ServeHTTP 里少做事”。
	//
	// 它不提供：ORM、依赖注入、配置中心、模板引擎（模板是薄封装）。
	// 这也是 Go 生态的风格：一个库只解决一件事。
	// ========================================================================

	// Debug 模式会打印路由表、每条请求的调试信息；生产必须切 Release。
	gin.SetMode(gin.DebugMode)

	// gin.New() 是空的引擎；gin.Default() = New() + Logger + Recovery。
	// 这里手动装，方便看清每个中间件的作用。
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	// 自定义中间件：耗时统计。
	// 注意 r.Use 只对“之后注册”的路由生效，所以中间件必须写在路由前面。
	r.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next() // 放行后续 handler，执行完再回到这里（洋葱模型）
		log.Printf("%s %s cost=%v", c.Request.Method, c.Request.URL.Path, time.Since(start))
	})

	// ========================================================================
	// 2. 路由
	// ------------------------------------------------------------------------
	// Gin 用基数树（radix tree）存路由，每个 HTTP method 一棵。
	// 匹配时按路径逐字节比较，复杂度 O(路径长度)，无反射、无正则。
	// 这就是它比“遍历路由表”快的根本原因。
	//
	// 两种参数：
	//   /user/:id      → 匹配一段（不含 /），c.Param("id")
	//   /static/*filepath → 匹配剩余全部，c.Param("filepath")
	//
	// 冲突规则：/user/:id 和 /user/new 可以共存，静态段优先于参数段。
	// 但 /user/:id 和 /user/:name 会 panic —— 同一位置不能有两个参数名。
	// ========================================================================

	r.GET("/ping", func(c *gin.Context) {
		// gin.H 就是 map[string]any 的别名，写起来短而已。
		c.JSON(http.StatusOK, gin.H{"message": "pong"})
	})

	r.GET("/user/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.Param("id")})
	})

	r.GET("/search", func(c *gin.Context) {
		kw := c.DefaultQuery("kw", "")
		page := c.DefaultQuery("page", "1")
		c.JSON(http.StatusOK, gin.H{"kw": kw, "page": page})
	})

	// ========================================================================
	// 3. Context 池化
	// ------------------------------------------------------------------------
	// *gin.Context 来自 sync.Pool，请求结束会被 Put 回去复用。
	// 这带来两条铁律：
	//   ① 不能在 goroutine 里直接用它——请求结束后它可能已被别的请求复用。
	//      需要异步用，先 c.Copy() 复制一份。
	//   ② 不能把 c 存进全局变量或结构体长期持有。
	//
	// 它和标准库 context.Context 不是一个东西：
	//   gin.Context 是“请求上下文 + 参数 + 响应器”的集合体，
	//   标准库那个在 c.Request.Context() 里，用于超时/取消传播。
	// ========================================================================

	// ========================================================================
	// 5. 参数绑定与校验
	// ------------------------------------------------------------------------
	// ShouldBindJSON 读取 c.Request.Body 并反序列化，再跑 binding 校验。
	// 它不写响应，错误交给你处理——这是推荐用法。
	// Bind 系列会自动写 400 并 Abort，行为藏在库里，调试时容易懵。
	//
	// 注意：Body 是一次性的流，读一次就没了；想重复读要自己缓存。
	// ========================================================================
	r.POST("/login", func(c *gin.Context) {
		var req LoginReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "name": req.Name})
	})

	// ========================================================================
	// 4. 中间件：洋葱模型
	// ------------------------------------------------------------------------
	// 一条链是 []HandlerFunc。执行到某个 handler 时调用 c.Next() 进入下一个，
	// 后面的都执行完，再回到 Next() 之后继续——入栈再出栈，像洋葱。
	//
	// c.Abort()：把 index 设成最大值，后续 handler 不再执行，但当前函数继续跑完；
	// 常配 c.AbortWithStatusJSON(401, ...) 做鉴权。
	//
	// 顺序举例：A(前置) → B(前置) → handler → B(后置) → A(后置)。
	// 所以“统一响应包装”“耗时统计”要写在后置位置。
	// ========================================================================

	// ========================================================================
	// 6. 响应
	// ------------------------------------------------------------------------
	// c.JSON / c.String / c.Data / c.File / c.Redirect。
	// c.JSON 内部是 json.Marshal 后写 Content-Type 和状态码，只写一次，重复写会 warning。
	// ========================================================================

	// ========================================================================
	// 7. 生产配置
	// ------------------------------------------------------------------------
	// (1) TrustedProxies：Gin 默认信任所有代理，
	//     X-Forwarded-For 可以被客户端伪造，导致日志/限流里的 IP 是假的。
	//     生产必须显式设置：r.SetTrustedProxies([]string{"10.0.0.0/8"})。
	// (2) 读超时：默认 http.Server 没有超时，慢连接能一直占着 goroutine。
	//     要给 ReadHeaderTimeout / ReadTimeout / WriteTimeout 赋值。
	// (3) 优雅关闭：收到 SIGTERM 后停止接收新连接，等在途请求跑完。
	//     这是 K8s 滚动更新不掉请求的关键。
	// ========================================================================

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	go func() {
		// ErrServerClosed 是 Shutdown 主动触发的，属于正常退出，不能当错误。
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down ...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("forced shutdown: ", err)
	}
	log.Println("server exited")
}

// ============================================================================
// 8. 面试题（答案要点，完整版见 ../README.md）
// ----------------------------------------------------------------------------
// Q1 Gin 的路由为什么快？
//    A 基数树按字节匹配，O(路径长度)，无反射无正则；静态段优先。
//
// Q2 *gin.Context 能放到 goroutine 里用吗？
//    A 不能。它来自 sync.Pool，请求结束即被复用；要异步用先 c.Copy()。
//
// Q3 中间件的执行顺序？
//    A 洋葱模型：Next 之前是请求阶段（顺序），Next 之后是响应阶段（逆序）。
//
// Q4 ShouldBind 和 Bind 的区别？
//    A Bind 出错会自动写 400 并 Abort；ShouldBind 只返回 error，交给你处理。
//
// Q5 gin.Context 和 context.Context 什么关系？
//    A 不是一个东西。标准库 Context 在 c.Request.Context() 里，负责超时/取消；
//      gin.Context 是请求级的聚合对象（参数、响应、中间件数据）。
//
// Q6 为什么生产要 SetTrustedProxies？
//    A 默认信任任意代理，X-Forwarded-For 可伪造，ClientIP 拿到假地址。
//
// Q7 如何做到零停机发布？
//    A http.Server + Shutdown(ctx) 优雅关闭，配合 K8s 的 preStop 与就绪探针。
// ============================================================================
