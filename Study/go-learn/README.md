# Go 学习区（go-learn）

> 独立 module，和 `IMchat/ginchat` 完全隔离：依赖各自解析，互不影响。
> 这里只放**可运行的学习示例**与笔记，不放业务代码。

## 怎么跑

```bash
cd E:\GOstudy\Study\go-learn
go run ./gorm     # 需要 MySQL 已启动，且存在 ginchat 库
go run ./gin      # 浏览器打开 http://127.0.0.1:8080/ping
```

## 目录

| 文件 | 内容 |
| --- | --- |
| `gorm/main.go` | GORM v2 原理笔记 + 可运行 CRUD/事务 |
| `gin/main.go` | Gin 原理笔记 + 可运行路由/中间件/优雅关闭 |
| `README.md` | 学习路线、代码导读、面试题库 |

两个文件都是**注释即教材**：每节先讲原理，再看代码，最后看坑。

---

## 一、学习路线（从语法到工程）

按这个顺序走，每一步都能跑出东西，不要跳。

| 阶段 | 要掌握 | 对应产出 |
| --- | --- | --- |
| 1 语言层 | package/import、变量、函数、struct、interface、error、defer、goroutine、channel | `Study/cdoe` 里的练习 |
| 2 数据层 | SQL 基础 → `database/sql` → GORM → 索引与事务 | `go-learn/gorm` |
| 3 Web 层 | `net/http` → Gin → 路由/中间件/校验/鉴权 | `go-learn/gin` |
| 4 工程层 | 分层（handler/service/repo）、配置、日志、错误码、优雅关闭 | `IMchat/ginchat` |
| 5 进阶 | context 链路、连接池调参、缓存、消息队列、可观测性 | 待补 |

**关键判断标准**：能不看笔记，从零写一个「带登录 + 增删改查 + 分页」的 HTTP 服务，第 2、3 阶段才算过。

---

## 二、代码导读

### `gorm/main.go`

1. GORM 到底做了什么（反射 → 子句 → database/sql 的完整链路）
2. 连接：dsn 每个参数的意义、连接池三个参数怎么调
3. 模型：表名/列名的命名策略，tag 是解析器的输入
4. 迁移：AutoMigrate 的能力边界
5. 增：主键回填的两种机制（LastInsertId / RETURNING）
6. 查：First/Take/Find 差异、链式“克隆”机制与条件串味
7. 改：零值陷阱的底层原因（reflect.IsZero）
8. 删：软删除如何被自动注入条件
9. 事务：tx 与 db 的铁律、panic 回滚、SAVEPOINT
10. 进阶：N+1/Preload、Context、预编译

### `gin/main.go`

1. Gin 是什么：只是 `http.Handler` 的一层封装
2. 路由：基数树为什么是 O(路径长度)
3. Context：sync.Pool 池化带来的两条铁律
4. 中间件：洋葱模型、`Next` 与 `Abort`
5. 绑定：`ShouldBind` 与 `Bind` 的区别、Body 只能读一次
6. 响应：`c.JSON` 的写入语义
7. 生产：ReleaseMode、TrustedProxies、超时、优雅关闭

---

## 三、面试题库

> 用法：先自己答，答不出再展开看要点。只看不答没用。

### GORM

**1. `*gorm.DB` 是并发安全的吗？**

- 链式方法（`Where/Order/Limit`）每次都 `getInstance()` 克隆新实例，各自持有独立 `Statement`
- 所以多个 goroutine 各自链式调用是安全的
- 但共享一个**已带条件**的实例会累积条件（“条件串味”），这属于误用

**2. 为什么 `Updates(struct)` 不更新零值？怎么强制？**

- GORM 用反射逐字段 `IsZero()` 判断，`0`/`""`/`false` 被视为“没打算改”
- 强制：`Updates(map[string]any{...})` 或 `Select("Field1","Field2").Updates(...)`

**3. 软删除底层怎么实现？有什么代价？**

- 识别 `gorm.DeletedAt` **类型**的字段，在子句阶段自动加 `deleted_at IS NULL`，删除改写为 UPDATE
- 代价：唯一索引会与“已删除但未清理”的行冲突 → 改成 `(email, deleted_at)` 联合唯一

**4. 事务里误用外层 `db` 会怎样？**

- 那条语句走另一条连接、在事务之外，回滚不到它，原子性被破坏
- 特征：事务里一部分生效、一部分不生效，且难复现

**5. `AutoMigrate` 为什么不能上生产？**

- 不可回滚；不删列，schema 会越来越脏
- 大表加列/改类型会锁表
- 多实例同时启动并发执行会互相打架

**6. `Preload` 和 `Joins` 怎么选？**

- 一对多、要正确分页 → `Preload`（两条 SQL，避免行数放大）
- 一对一/多对一、需要按关联字段过滤排序 → `Joins`
- 两者都优于 N+1 的循环查询

**7. GORM 和 sqlx/原生 SQL 怎么选？**

- 业务 CRUD 密集、需要 hook/软删/关联 → GORM
- 报表、复杂 SQL、极致性能、SQL 必须可控 → sqlx 或原生

**8. 线上慢查询怎么定位？**

- 先开 GORM 的 logger 慢查询阈值，拿到具体 SQL
- 再 `EXPLAIN` 看是否走索引、是否回表、是否 filesort
- 常见原因：缺索引、`WHERE` 用了函数、`LIKE "%x"`、深分页 `LIMIT 100000,10`

### Gin

**1. Gin 路由为什么快？**

- 基数树（radix tree）按字节匹配，复杂度 O(路径长度)
- 无反射、无正则；静态段优先于参数段

**2. `*gin.Context` 能塞进 goroutine 吗？**

- 不能。它来自 `sync.Pool`，请求结束就归还复用
- 异步场景必须 `c.Copy()`，且不要再写响应

**3. 中间件执行顺序？**

- 洋葱模型：`c.Next()` 之前按注册顺序，之后按相反顺序
- `c.Abort()` 把索引置到末尾，后续 handler 不再执行

**4. `ShouldBind` 和 `Bind` 的区别？**

- `Bind` 出错自动写 400 并 Abort，控制流藏在库里
- `ShouldBind` 只返回 error，由你决定状态码与响应体（推荐）

**5. `gin.Context` 和 `context.Context` 是一回事吗？**

- 不是。标准库 `Context` 在 `c.Request.Context()` 里，负责超时与取消
- `gin.Context` 是聚合体：参数、响应器、中间件共享数据
- 数据库调用应传 `c.Request.Context()` 给 `db.WithContext()`

**6. 为什么要 `SetTrustedProxies`？**

- 默认信任所有代理，`X-Forwarded-For` 可伪造，`ClientIP()` 拿到假 IP
- 影响日志、限流、风控；生产要显式配置可信网段

**7. 怎么做零停机发布？**

- `http.Server` + `Shutdown(ctx)`：停止接收新连接，等在途请求结束
- 配合 K8s 的 preStop 钩子与就绪探针，避免流量打到正在退出的实例

### MySQL / 通用

**1. 为什么索引用 B+ 树而不是哈希/二叉树？**

- B+ 树非叶子节点只存键，扇出大、树高低，磁盘 IO 少
- 叶子节点有序且用链表相连，天然支持范围查询与排序；哈希只支持等值

**2. 最左前缀原则？**

- 联合索引 `(a,b,c)` 只能被 `a`、`a,b`、`a,b,c` 有效利用
- `b` 或 `b,c` 单独查询用不上；范围查询会截断后面的列

**3. 事务隔离级别与 MVCC？**

- 默认 RR（可重复读）；MVCC 靠 undo log + read view 实现快照读
- RR 下快照读不加锁，当前读（`FOR UPDATE`）加锁；幻读由间隙锁处理

**4. 连接池参数怎么定？**

- `MaxOpenConns` ≤ MySQL `max_connections` ÷ 实例数
- `ConnMaxLifetime` 要小于 MySQL `wait_timeout`，否则会拿到被服务端关掉的死连接

**5. 什么是 N+1？怎么发现？**

- 查 N 条主记录，再为每条各查一次关联 = N+1 条 SQL
- 发现方式：打开 SQL 日志数条数；或用 `Preload`/`Joins` 对比

---

## 四、怎么用这份资料

1. **先跑通**，让代码在你机器上真的执行一次（有输出、有 SQL 日志）
2. **再看注释**，每读到一句“为什么”，停下来自己推一遍
3. **合上文件**，只看面试题，口述答案
4. **答不出的**，回到对应章节重读，而不是直接背答案

> 高级工程师和初级的差距，不在 API 记得多，而在**能不能解释清楚“为什么是这样”**。
> 这份笔记的注释，都是围绕这句话写的。
