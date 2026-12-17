package models

import (
	"fmt"
	"ginchat/utils"

	"gorm.io/gorm"
)

type UserBasic struct {
	gorm.Model    //里面已经包含了id
	Name          string
	PassWord      string
	Phone         string
	Email         string
	Identity      string //身份
	ClientIp      string
	ClientPort    string
	LoginTime     uint64
	HeartbeatTime uint64 //心跳时间
	LogoutTime    uint64
	IsLogout      bool
	DeviceInfo    string //设备信息
}

func (table *UserBasic) TableName() string {
	return "userBasic"
}

func GetUserList() []*UserBasic {
	// 用空切片：Find 会按实际行数填充。预分配 10 个 nil 元素容易误以为有 10 条数据。
	var data []*UserBasic
	utils.DB.Find(&data)
	for _, v := range data {
		fmt.Println(v)
	}
	return data
}
