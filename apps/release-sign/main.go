// Command release-sign writes an Ed25519 signature next to an official package.
// It never sends the private key to the website or to a desktop client.
package main

import (
	"allstack/internal/desktopupdate"
	"crypto/ed25519"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	log.SetFlags(0)
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	path := os.Getenv("ALLSTACK_SIGNING_KEY")
	if path == "" {
		path = filepath.Join(home, ".config", "allstack", "update-ed25519.key")
	}
	initKey := flag.Bool("init", false, "仅首次初始化，在本机生成密钥并输出公钥")
	check := flag.Bool("check", false, "只检查本机更新签名密钥")
	verify := flag.Bool("verify", false, "校验现有安装包和签名，输出 SHA-256 与 GitHub 文件名")
	flag.Parse()
	if *verify {
		if flag.NArg() != 3 {
			log.Fatal("用法：release-sign -verify <平台> <版本> <安装包路径>")
		}
		name := desktopupdate.GitHubFilename(flag.Arg(0), flag.Arg(1))
		a, err := desktopupdate.ReadArtifact(flag.Arg(2), flag.Arg(0), flag.Arg(1))
		if err != nil {
			log.Fatal(err)
		}
		sig, err := os.ReadFile(flag.Arg(2) + ".sig")
		if err != nil || name == "" || len(sig) > 89 || !a.Verify(desktopupdate.PublicKey, strings.TrimSpace(string(sig))) {
			log.Fatal("发布文件签名校验失败")
		}
		fmt.Println(a.SHA256 + "  " + name)
		return
	}
	if *initKey {
		pub, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			log.Fatal(err)
		}
		if err := writeNew(path, private.Seed(), 0600); err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != ed25519.SeedSize {
		log.Fatal("请配置受保护的原始更新签名密钥（ALLSTACK_SIGNING_KEY，文件权限 0600）。不要重新生成密钥。")
	}
	seed, err := os.ReadFile(path)
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("无法读取更新签名密钥")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != desktopupdate.PublicKey {
		log.Fatal("签名密钥与客户端公钥不匹配")
	}
	if *check {
		return
	}
	if flag.NArg() != 3 {
		log.Fatal("用法：release-sign <平台> <版本> <安装包路径>")
	}
	a, err := desktopupdate.ReadArtifact(flag.Arg(2), flag.Arg(0), flag.Arg(1))
	if err != nil {
		log.Fatal(err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, a.Message()))
	if !a.Verify(desktopupdate.PublicKey, sig) {
		log.Fatal("安装包信息或签名校验失败")
	}
	if err := writeNew(flag.Arg(2)+".sig", []byte(sig+"\n"), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("更新签名已生成 %s.sig\n", filepath.Base(flag.Arg(2)))
}
func writeNew(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
