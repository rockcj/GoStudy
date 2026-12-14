package main

// ============================================================================
// GORM v2 系统笔记（可运行）
//
// 怎么读这份文件：
//   每节先讲【原理】，再看【代码】，最后看【坑】。文末有【面试题】。
//   想真正搞懂 GORM，别背 API，背它生成 SQL 的那条链路。
//
// 目录
//   1. GORM 到底做了什么（底层链路）
//   2. 连接：dsn、连接池、*gorm.DB 是什么
//   3. 模型：结构体 → 表的映射规则
//   4. 迁移：AutoMigrate 的能力边界
//   5. 增：Create 与主键回填
//   6. 查：First/Take/Find 的差异与“链式克隆”
//   7. 改：零值陷阱的底层原因
//   8. 删：软删除是怎么自动加条件的
//   9. 事务：tx 与 db 的区别
//  10. 进阶：N+1、Context、连接池调参
//  11. 面试题
// ============================================================================

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ============================================================================
// 1. GORM 到底做了什么
// ----------------------------------------------------------------------------
// GORM = 反射 + SQL 子句构建器 + database/sql。它不接管网络，也不自己实现驱动。
//
// 一次 db.Create(&u) 的完整链路：
//   ① Create() 拿到一个“克隆”的 *gorm.DB（不是原对象）
//   ② 依次执行注册的 callback：before_create → create → after_create
//   ③ schema.Parse 用反射解析结构体 → 结果缓存进 sync.Map（不是每次都反射）
//   ④ clause 构建器拼出 INSERT INTO users (name,age,...) VALUES (?,?,...)
//   ⑤ 交给底层 *sql.DB（连接池）执行，driver 负责协议与参数编码
//   ⑥ MySQL 返回 LastInsertId，反射写回 u.ID
//
// 记住这条链，下面所有“为什么”都能自己推出来。
// 也正因为 ④ 是“拼子句”，你才能用 db.ToSQL() 在调试时看到最终 SQL。
// ============================================================================

// ============================================================================
// 3. 模型：结构体 → 表
// ----------------------------------------------------------------------------
// 命名策略（默认 schema.NamingStrategy）：
//   User      → users        （蛇形 + 复数）
//   UserBasic → user_basics  （复数化由 github.com/jinzhu/inflection 完成）
//   字段 Name → name
//
// 为什么要有“复数”？为了和 Rails/ActiveRecord 的约定一致，方便跨语言团队。
// 想改：实现 TableName()，或全局改 NamingStrategy。
//
// tag 不是注释，是 schema 解析器的输入：
//   primaryKey / autoIncrement / size / not null / default / index / uniqueIndex
//   没有 tag 时 GORM 按 Go 类型猜列类型（int → bigint、string → longtext …）
// ============================================================================

type User struct {
	ID    uint   `gorm:"primaryKey"`             // 主键，默认自增
	Name  string `gorm:"size:32;not null;index"` // varchar(32) + 普通索引
	Age   int    `gorm:"default:18"`             // 不传时数据库填 18
	Email string `gorm:"size:64;uniqueIndex"`    // 唯一索引（并发安全的最后一道防线）

	// 这三个字段是 GORM 的“约定名”，不用 tag 也会自动维护：
	CreatedAt time.Time // 插入时自动填
	UpdatedAt time.Time // 每次 Update 自动填

	// DeletedAt 的类型必须是 gorm.DeletedAt（不是 time.Time），
	// GORM 解析时靠“类型”识别软删除，而不是靠字段名。
	DeletedAt gorm.DeletedAt `gorm:"index"`

	Messages []Message // 一对多，后面 N+1 会用到
}

// 默认表名是 user_basics，这里显式改成 users。
func (User) TableName() string { return "users" }

type Message struct {
	ID     uint
	UserID uint   // 外键，GORM 按 UserID 关联 User
	Body   string `gorm:"size:255"`
}

func main() {
	// ========================================================================
	// 2. 连接
	// ------------------------------------------------------------------------
	// dsn 三段：账号:密码@tcp(地址:端口)/库名?参数
	//   parseTime=True  必须加，否则 DATETIME 无法扫描进 time.Time
	//   charset=utf8mb4 必须用 mb4，MySQL 的 utf8 只有 3 字节，存不了 emoji
	//   loc=Local       时区，不加会和数据库时区错位
	//   interpolateParams=true 可选，让驱动在客户端拼参数，少一次 round-trip
	// ========================================================================
	dsn := "root:root@tcp(127.0.0.1:3306)/ginchat?charset=utf8mb4&parseTime=True&loc=Local"

	// gorm.Open 做两件事：构造 dialector、Ping 一次验证连通性。
	// Logger 打开 Info 是学习期最有效的工具：能直接看到每一条 SQL 与耗时。
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatalf("连接失败: %v", err)
	}

	// *gorm.DB 本身不是连接池！它是“语句构造器 + 配置”。
	// 真正的池子是 database/sql 的 *sql.DB，用 db.DB() 取出来。
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("取连接池失败: %v", err)
	}
	// 调参原则：
	//   MaxOpenConns  ≤ MySQL max_connections / 实例数，否则高峰期互相挤爆
	//   ConnMaxLifetime 必须小于 MySQL wait_timeout（默认 8h），否则拿到已被服务端关掉的死连接
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	defer sqlDB.Close() // v2 关闭的是底层 *sql.DB，不是 db.Close()

	// ========================================================================
	// 4. 迁移
	// ------------------------------------------------------------------------
	// AutoMigrate 会：建表、补新列、补索引、尝试修正列类型。
	// 它不会：删列、删表、迁移数据、处理重命名。
	// 所以它只适合开发期；生产要用版本化迁移工具（golang-migrate / goose / atlas）。
	// 面试常问：“为什么 AutoMigrate 不能上生产？”——回答“不可回滚 + 不会删列 + 大表加列会锁表”。
	// ========================================================================
	if err := db.AutoMigrate(&User{}, &Message{}); err != nil {
		log.Fatalf("迁移失败: %v", err)
	}

	// ========================================================================
	// 5. 增
	// ------------------------------------------------------------------------
	// Create 生成：INSERT INTO users (name,age,email,created_at,updated_at) VALUES (?,?,?,?,?)
	// 自增主键有两种回填方式：
	//   MySQL      → LastInsertId()
	//   PostgreSQL → INSERT ... RETURNING id
	// 所以必须传指针 &u，否则回填不回来（值传递是副本）。
	// ========================================================================
	u := User{Name: "张三", Age: 18, Email: "zs@example.com"}
	if err := db.Create(&u).Error; err != nil {
		log.Fatalf("插入失败: %v", err)
	}
	fmt.Println("新增 ID =", u.ID)

	// 批量插入：一条 INSERT 多个 VALUES，比循环单条快一个数量级。
	// 注意：一次别超 1000 行，否则包体、锁、binlog 都会出问题。
	// db.Create(&[]User{{Name: "a"}, {Name: "b"}})

	// ========================================================================
	// 6. 查
	// ------------------------------------------------------------------------
	// First(&x, id)  → WHERE id = ? ORDER BY id LIMIT 1，查不到返回 ErrRecordNotFound
	// Take(&x)       → 不带 ORDER BY，只取一条（更快，但结果不确定）
	// Last(&x)       → ORDER BY id DESC LIMIT 1
	// Find(&slice)   → 查多条，查不到返回空切片，不报错 ★
	//
	// ★ 面试点：为什么 First 要报错、Find 不报？
	//   因为“单条查询”的语义里，0 行 = 预期之外；“列表查询”的 0 行是合法结果。
	//
	// 用 errors.Is 而不是 ==，是因为 GORM 可能包装错误。
	// ========================================================================
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var one User
	err = db.WithContext(ctx).First(&one, u.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fmt.Println("没找到这条记录")
	} else if err != nil {
		log.Fatalf("查询失败: %v", err)
	}
	fmt.Printf("单条: %+v\n", one)

	var list []User
	db.WithContext(ctx).Where("age >= ?", 18).Order("id desc").Limit(10).Find(&list)
	fmt.Println("条数 =", len(list))

	var cnt int64
	db.Model(&User{}).Count(&cnt)
	fmt.Println("总数 =", cnt)

	// ----------------------------------------------------------------
	// 链式调用为什么会“克隆”？（高频面试题）
	// ----------------------------------------------------------------
	// db.Where(...) 不会修改 db，而是调用 getInstance() 返回一个新的 *gorm.DB，
	// 内部重新分配 Statement/Clauses。所以在同一个 db 上反复链式是安全的：
	//
	//   db.Where("a = ?", 1).Find(&x)
	//   db.Where("b = ?", 2).Find(&y)   // 不会带上 a 的条件
	//
	// 但如果你把中间结果存进变量，条件就会累积：
	//
	//   q := db.Where("a = ?", 1)
	//   q.Where("b = ?", 2).Find(&x)    // a AND b
	//   q.Find(&y)                      // 仍然 a —— 这就是“条件串味”
	//
	// 结论：链式对象当“表达式”用完即弃，别当“可复用查询对象”存起来。
	// 真要复用，用 Session(&gorm.Session{}) 显式隔离。

	// ========================================================================
	// 7. 改：零值陷阱
	// ------------------------------------------------------------------------
	// Update("age", 20) → SET age = 20
	// Updates(struct)   → 只把“非零值”字段拼进 SET
	// Save(&user)       → 所有字段都写（包括零值）
	//
	// 为什么 Updates 跳过零值？
	//   它用反射对每个字段做 reflect.Value.IsZero() 判断，
	//   0 / "" / false 都被当成“调用方没想改”，于是不进 SET。
	//   设计动机：方便只传变更字段，避免把没加载的字段冲成零值。
	//
	// 想显式改零值：用 map，或 Select 指定字段。
	//   db.Model(&u).Updates(map[string]any{"age": 0})
	//   db.Model(&u).Select("Age").Updates(User{Age: 0})
	//
	// 面试延伸：Save 在无主键时 INSERT、有主键时 UPDATE，
	// 所以别把它当纯更新用，否则一条脏数据能被“保存”成新行。
	// ========================================================================
	db.Model(&User{}).Where("id = ?", u.ID).Update("age", 20)
	db.Model(&User{}).Where("id = ?", u.ID).Updates(User{Age: 21, Email: "new@example.com"})
	db.Model(&User{}).Where("id = ?", u.ID).Updates(map[string]any{"age": 0}) // 零值必须用 map

	// ========================================================================
	// 8. 删：软删除的实现
	// ------------------------------------------------------------------------
	// 模型里有 gorm.DeletedAt 字段时：
	//   查询 → 自动追加 WHERE deleted_at IS NULL
	//   删除 → 改写成 UPDATE users SET deleted_at = now() WHERE id = ?
	// 这发生在“构建子句”阶段，对调用方完全透明。
	//
	// 绕过：Unscoped() 清除软删除子句，恢复成普通 SELECT / DELETE。
	// 注意 Unscoped().Delete 是物理删除，误用不可恢复。
	//
	// 面试点：软删除的代价——唯一索引会冲突（删掉的记录仍占着唯一键），
	// 常见解法是把唯一索引改成 (email, deleted_at) 联合唯一。
	// ========================================================================
	tmp := User{Name: "待删", Email: "tmp@example.com"}
	if err := db.Create(&tmp).Error; err != nil {
		log.Fatalf("插入失败: %v", err)
	}
	db.Delete(&tmp)           // 软删除：UPDATE ... SET deleted_at
	db.Unscoped().Delete(&tmp) // 物理删除：真 DELETE

	// ========================================================================
	// 9. 事务
	// ------------------------------------------------------------------------
	// db.Transaction(fc) 内部：Begin → fc(tx) → 返回 nil 则 Commit，否则 Rollback。
	// 它在 defer 里 recover：fc 里 panic 会先回滚再把 panic 抛出去，不留半截事务。
	//
	// ★ 铁律：事务内所有操作必须用 tx。用外层 db 等于走另一条连接、在事务之外，回滚不到它。
	// ★ 嵌套调用 db.Transaction 用的是 SAVEPOINT，不是新事务。
	// ========================================================================
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&User{Name: "李四", Email: "ls@example.com"}).Error; err != nil {
			return err // 返回非 nil 自动回滚
		}
		return tx.Model(&User{}).Where("name = ?", "李四").Update("age", 30).Error
	})
	if err != nil {
		log.Println("事务回滚:", err)
	}

	// ========================================================================
	// 10. 进阶
	// ------------------------------------------------------------------------
	// (1) N+1：查 10 个用户再逐个查消息 = 11 条 SQL。
	//     Preload("Messages") → 先查 users，再 WHERE user_id IN (...) 查消息，共 2 条。
	//       db.Preload("Messages").Find(&users)
	//     Joins("Messages") → 单条 JOIN，但行数被放大、难以正确分页。
	//
	// (2) Context：db.WithContext(ctx) 让超时/取消真正传到 driver；
	//     否则请求已经断开，SQL 还在数据库里跑。
	//     Gin 里就是 db.WithContext(c.Request.Context())。
	//
	// (3) 预编译：PrepareStmt: true 缓存 prepared statement，高频同 SQL 更快；
	//     MySQL 还可用 dsn 的 interpolateParams=true 在客户端拼参数，省一次往返。
	//
	// (4) 看 SQL：db.Debug() 临时打印，或给 logger 配慢查询阈值。
	// ========================================================================
	fmt.Println("done")
}

// ============================================================================
// 11. 面试题（答案要点，完整版见 ../README.md）
// ----------------------------------------------------------------------------
// Q1 *gorm.DB 并发安全吗？
//    A 链式方法每次克隆新实例，所以各 goroutine 各自链式调用是安全的；
//      但共享一个已带条件的实例会串味，因为状态放在 Statement 里。
//
// Q2 为什么 Updates(struct) 不更新零值？怎么强制？
//    A 反射 IsZero 判断；用 map 或 Select 指定字段。
//
// Q3 软删除底层怎么实现？
//    A 识别 gorm.DeletedAt 类型，在子句阶段注入 deleted_at IS NULL 并改写 DELETE；
//      Unscoped 清除该子句。
//
// Q4 事务里用 db 而不是 tx 会怎样？
//    A 那条语句走独立连接、在事务之外，回滚不到，原子性被破坏。
//
// Q5 AutoMigrate 为什么不能上生产？
//    A 不可回滚、不删列、大表加列锁表、多实例并发执行会互相打架。
//
// Q6 Preload 和 Joins 怎么选？
//    A 一对多要分页用 Preload（两条 SQL）；一对一/多对一或需按关联字段过滤用 Joins。
//
// Q7 GORM 和 sqlx 怎么选？
//    A 业务 CRUD 多、要 hook/软删/关联 → GORM；追求 SQL 可控、性能敏感 → sqlx/原生。
// ============================================================================


