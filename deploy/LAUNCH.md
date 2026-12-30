# 一行 · 首次上线

此包面向使用 systemd 和 Nginx 的 Linux x86-64 服务器。域名为 `s.somecoder.cn`，包含首页、学生站、后台、已发布教程和四个桌面安装包。首次部署库不含账号和私人草稿。**不要把部署包或 data 目录提供给学生下载**，其中有离线判题数据。只对外开放 Nginx 入口。

## 启动

1. 将域名解析至服务器，准备域名对应的 TLS 证书。确认 8080 端口空闲，并准备好 curl、openssl、sha256sum、systemd 和 Nginx。SQLite 已编译到服务中。
2. 把压缩包解压到网站根目录以外，在解压目录里执行以下命令。脚本只用于新机器，发现现有目录会停止。安装后进程以 allstack 用户监听本机 8080。

```sh
sudo ./first-install.sh
sudo cat /etc/allstack/bootstrap.env
curl -fsS http://127.0.0.1:8080/api/releases
```

3. 保存这次随机生成的登录凭据。检查 nginx.conf.example 里的证书路径。确认该域名没有其他站点配置、Nginx 已加载 conf.d 下的配置，再执行以下命令。

```sh
sudo install -m 0644 nginx.conf.example /etc/nginx/conf.d/allstack.conf
sudo nginx -t && sudo systemctl reload nginx
curl -fsS https://s.somecoder.cn/healthz
```

4. 打开 [首页](https://s.somecoder.cn/)、[学习地图](https://s.somecoder.cn/learn/) 和 [管理后台](https://s.somecoder.cn/admin/)。登录成功后执行下面两条命令，移除用于首次启动的明文凭据。此操作不会更改管理员密码。

```sh
sudo unlink /etc/allstack/bootstrap.env
sudo systemctl restart allstack
```

## 更新和备份

- 在「课程内容」编辑并保存草稿，在「发布审核」检查并发布。学生网页刷新、桌面端联网启动或点「同步课程」后可看到新版本。首次完全断网的设备只拥有安装包内的课程。修改判题规则后，随包旧版题库不能代替新规则，需联网判题或更新离线包。
- 日常更新见 [GitHub 发布与回滚](../docs/DEPLOYMENT.md#github-releases-发布与回滚)。在「安装包」中导入 GitHub 标签，核对后点「发布全部平台」。每个平台只公开一个当前版本，测试期间直接发布 Beta。参阅[测试版与反馈](../docs/BETA.md)。正式版 v0.3.0 起支持启动检查和一键更新，旧版须先手动升级一次。重新发布旧包不会强制学生降级。上传限制为每个文件 1 GiB。如果还使用 CDN 或网关，也要配置对应的上传限制和超时。
- 这批 Windows 文件未签名。Mac 应用只有本机临时签名，尚未完成 Developer ID 签名及公证。正式分发前在目标系统上验证系统提示、安装和运行情况。
- 服务数据在 `/var/lib/allstack`。请备份 `server.db` 和 `releases/`，确保文件与库里的发布记录匹配。可以暂停更新安装包时使用 `sudo /opt/allstack/sqlite-backup.sh /var/lib/allstack/server.db /var/backups/allstack`，并复制 releases 目录。该备份脚本需安装 sqlite3 命令行工具。
- 升级服务前先备份，只替换程序或对应网页构建目录，保留 `/etc/allstack` 和整个 `/var/lib/allstack`。不要再次安装首发库。使用 `sudo journalctl -u allstack -n 100` 查看运行日志。
- 网站、即时练习和本地验收可以独立运行。在线综合作业的容器复验还需用项目中的 `scripts/build-replay.sh` 准备 Docker 镜像，并让服务账号访问对应的 Docker 环境。GitHub 身份绑定需要在 `/etc/allstack/server.env` 中配置自己的 GitHub Client ID。参见项目的 docs/ISOLATED_REPLAY.md。
