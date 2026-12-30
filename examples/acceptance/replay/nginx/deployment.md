# 练习站点复验示例

- `nginx -t` 已通过，终端输出 `syntax is ok` 和 `test is successful`。
- `curl -i http://127.0.0.1:8088/` 返回 200，网页标题是“图书借阅”。
- `curl -i http://127.0.0.1:8088/api/health` 返回 200 和 `{"status":"ok"}`，响应头里有 `X-Allstack-Upstream: 127.0.0.1:8091`。

## 恢复原版本

在自己的练习站点目录恢复备份，使用 `cp site.conf.bak site.conf`。执行 `nginx -t`，配置检查通过后用 `nginx -s reload` 重新加载。再次打开首页和健康检查地址，确认响应正常。
