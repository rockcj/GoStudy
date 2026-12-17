package utils

import (
	"fmt"
	"log"
	"time"

	"github.com/spf13/viper"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB 是包级变量：整个进程共用同一个 *gorm.DB（它内部持有连接池）。
// 其他包用 utils.DB 访问。必须先在 main 里调用 InitMySql() 完成赋值，否则是 nil。
var DB *gorm.DB

func InitConfig() {
	viper.SetConfigName("app")
	viper.AddConfigPath("config")
	err := viper.ReadInConfig()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println("config inited:", viper.Get("mysql"))
}

func InitMySql() {
	db, err := gorm.Open(mysql.Open(viper.GetString("mysql.dsn")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatalf("连接失败: %v", err)
	}
	DB = db // 赋给包级变量，供 utils.DB 使用
	fmt.Println("MySql inited...")

	// 连接池：*gorm.DB 只是包装，真正的连接池在 *sql.DB 里
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("取连接池失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	// 注意：这里不能 defer sqlDB.Close()！
	// 那会在 InitMySql 返回时就把连接池关掉，之后所有查询都会报 "sql: database is closed"。
	// 连接池随进程存活，应在服务优雅关闭时再关。  所以应该写在整个程序的主程序func main()里，这样才能在服务结束后不忘记关闭连接池
}

// CloseDB 关闭底层连接池。只在"服务真正退出"时调用，不要在请求内或初始化函数内调用。
func CloseDB() {
	if DB == nil {
		return
	}
	if sqlDB, err := DB.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			log.Printf("关闭数据库失败: %v", err)
		}
	}
}

