package models

import "gorm.io/gorm"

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
