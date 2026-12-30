#!/bin/sh
# Only for a clean Linux host. Do not replace an existing data or app directory.
set -eu
umask 077
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] && [ "$(uname -sm)" = 'Linux x86_64' ] || { echo '请在 Linux x86-64 上用 sudo 执行。' >&2; exit 1; }
for tool in systemctl openssl sha256sum install useradd curl; do
  command -v "$tool" >/dev/null || { echo "缺少 $tool" >&2; exit 1; }
done
for path in /var/lib/allstack /opt/allstack /etc/allstack /etc/systemd/system/allstack.service; do
  if [ -e "$path" ] || [ -L "$path" ]; then
    echo "$path 已存在。此脚本只适用于全新部署，不会覆盖现有服务或进度。" >&2
    exit 1
  fi
done
sha256sum -c SHA256SUMS
if ! id allstack >/dev/null 2>&1; then
  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin allstack
fi
install -d -m 0755 /opt/allstack
install -d -m 0700 /etc/allstack
install -d -m 0700 -o allstack -g allstack /var/lib/allstack /var/lib/allstack/releases
install -m 0600 -o allstack -g allstack data/server.db /var/lib/allstack/
install -m 0600 -o allstack -g allstack data/releases/*.bin /var/lib/allstack/releases/
install -m 0755 allstack-server sqlite-backup.sh /opt/allstack/
for site in student-dist admin-dist; do
  install -d -m 0755 "/opt/allstack/$site/assets"
  install -m 0644 "$site/index.html" "/opt/allstack/$site/"
  install -m 0644 "$site"/assets/* "/opt/allstack/$site/assets/"
done
install -m 0600 server.env.example /etc/allstack/server.env
password=$(openssl rand -hex 24)
printf 'APP_ADMIN_USERNAME=allstack-admin\nAPP_ADMIN_PASSWORD=%s\n' "$password" > /etc/allstack/bootstrap.env
unset password
install -m 0644 allstack.service /etc/systemd/system/allstack.service
systemctl daemon-reload
systemctl enable --now allstack.service
curl -fsS --retry 8 --retry-delay 1 --retry-connrefused http://127.0.0.1:8080/healthz
echo '服务已启动。使用 sudo cat /etc/allstack/bootstrap.env 在服务器上查看管理员凭据并妥善保存。'
echo '按照 README.md 配置域名和 HTTPS。首次登录确认后删除初始化文件并重启服务。'
