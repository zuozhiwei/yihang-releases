#!/bin/sh
# Build only course-owned inputs. No student code, host home, or .env in context.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
arch=$(docker info --format '{{.Architecture}}')
case "$arch" in aarch64|arm64) arch=arm64;; x86_64|amd64) arch=amd64;; *) echo "Unsupported Docker architecture $arch" >&2;exit 1;; esac
mkdir -p "$tmp/web/vue-builder" "$tmp/java"
npm --prefix packages/test-runner run build
cp packages/test-runner/package*.json packages/test-runner/build-vue.mjs "$tmp/web/"
cp packages/test-runner/vue-builder/package*.json "$tmp/web/vue-builder/"
cp -R packages/test-runner/dist "$tmp/web/"
cp deploy/replay/Dockerfile.web "$tmp/web/Dockerfile"
cp deploy/replay/Dockerfile.java "$tmp/java/Dockerfile"
cp deploy/replay/spring.xml "$tmp/java/pom.xml"
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$tmp/web/replay" ./apps/replay
cp "$tmp/web/replay" "$tmp/java/"
docker build -t allstack-replay-web:2 "$tmp/web"
if command -v mvn >/dev/null 2>&1; then
  mvn -B -f "$tmp/java/pom.xml" org.apache.maven.plugins:maven-dependency-plugin:3.8.1:copy-dependencies -DincludeScope=runtime -DoutputDirectory="$tmp/java/jars"
else
  docker run --rm -v "$tmp/java:/build" -w /build maven:3.9-eclipse-temurin-17 mvn -B org.apache.maven.plugins:maven-dependency-plugin:3.8.1:copy-dependencies -DincludeScope=runtime -DoutputDirectory=/build/jars
fi
docker build -t allstack-replay-java:2 "$tmp/java"
