package main

import (
	"fmt"
	"log"
	"time"

	"ginchat/models"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	dsn := "root:root@tcp(localhost:3306)/ginchat?charset=utf8&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatalf("连接失败: %v", err)
	}

	// 连接池：*gorm.DB 只是包装，真正的连接池在 *sql.DB 里
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("取连接池失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	defer sqlDB.Close()

	//如果没有则自动创建表，有则建表失败
	if err := db.AutoMigrate(&models.UserBasic{}); err != nil {
		log.Fatalf("建表失败: %v", err)
	}

	// ---------- 4. 增 ----------
	user := &models.UserBasic{}
	user.Name = "zhang3"
	if err := db.Create(&user).Error; err != nil {
		log.Fatalf("插入失败: %v", err)
	}

	u := &models.UserBasic{}
	//查询
	fmt.Println(db.First(u, user.ID))
	fmt.Println(u)
	//更新
	db.Model(user).Update("PassWord", "1234")
}
