# 网络编程

## 简介

网络编程有两种:  
    1. **TCP socket编程**，是网络编程的主流。之所以叫Tcp socket编程，是因为底层是基于Tcp/ip协议的。比如：QQ、微信等。(c/s结构)  
    2. b/s结构的**http编程**，我们使用浏览器去访问服务器时，使用的就是http协议，而http的底层依旧是tcp socket。

## 1.Gin中基本的HTTP method : RESTful APIs

| Method | 典型用法 | 
| --- | --- |
| GET | 查：检索资源 |
| POST | 创建资源 |
| PUT | 替换当前资源(一整个) |
| PATCH | 部分更新当前资源 |
| DELETE | 删除 |
| HEAT | 与GET类似，但没有主体，模糊搜索 |
| OPTIONS | 相当于与服务端握手 |


    OPTIONS: 当浏览器需要发起一个“可能具有副作用”的跨域请求时，它不会直接发送真正的请求。为了安全，它会先自动发送一个 OPTIONS 请求去“探路”，这个探路请求就叫 “预检请求”（Preflight Request）。

    预检请求的作用是：浏览器在问服务器：“你好，我来自 origin A，我想用 PUT 方法访问你的 /resource，并且会带上 X-Custom-Header 这个头，你允许吗？”

    服务器如果同意，会返回一个包含 Access-Control-Allow-Origin、Access-Control-Allow-Methods 等头部的响应，告诉浏览器“可以，我允许这些”。只有预检通过，浏览器才会发送真正的业务请求。如果预检失败，真正的请求就不会被发送，你会在控制台看到 CORS 错误。

    预检请求的触发条件：并非所有跨域请求都需要预检。当一个请求不满足以下所有“简单请求”条件时，浏览器就会先发送预检请求：
    • 方法：只能是 GET、HEAD 或 POST。
    • 手动设置的请求头：只能包含 Accept、Accept-Language、Content-Language、Content-Type 等少数几个“安全”头部。
    • Content-Type 的值：仅限于 application/x-www-form-urlencoded、multipart/form-data 或 text/plain。
    
    简单来说，只要你的跨域请求使用了 PUT、DELETE 等非简单方法，或者设置了像 Authorization、X-Requested-With 这样的自定义请求头，浏览器就会先发一个 OPTIONS 预检请求。
