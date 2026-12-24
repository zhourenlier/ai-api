// Command cryptokey 生成用于客户端请求与响应混合加密的 RSA-2048 PKCS#8 私钥 PEM 文件。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"project.com/pkg/cryptox"
)

// main 解析输出路径与密钥位数，生成新的 RSA 私钥并写入受保护权限的磁盘文件。
func main() {
	outPath := flag.String("out", "deploy/keys/crypto_private.pem", "RSA 私钥输出路径")
	bits := flag.Int("bits", cryptox.MinRSABits, "RSA 密钥位数（至少 2048）")
	force := flag.Bool("force", false, "若目标文件已存在是否允许覆盖")
	flag.Parse()

	if !*force {
		if _, err := os.Stat(*outPath); err == nil {
			log.Fatalf("target key file %q already exists (use -force to overwrite)", *outPath)
		}
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o700); err != nil {
		log.Fatalf("create key directory failed: %v", err)
	}
	_, pemBytes, err := cryptox.GeneratePrivateKey(*bits)
	if err != nil {
		log.Fatalf("generate rsa private key failed: %v", err)
	}
	if err := os.WriteFile(*outPath, pemBytes, 0o600); err != nil {
		log.Fatalf("write private key file failed: %v", err)
	}
	fmt.Printf("generated RSA-%d private key at %s\n", *bits, *outPath)
}
