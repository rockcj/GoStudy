package main

import (
	"ginchat/router"
)

func main(){
	r := router.Init()
	r.Run() //默认监听8080端口  换端口课写成r.Run(:8086)
}