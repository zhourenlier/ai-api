// Command syskey 读取本地配置为指定子系统与用户生成短时效 sysKey 调试令牌，仅限非生产联调使用。
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"project.com/conf"
	"project.com/pkg/internalauth"
)

// main 解析命令行参数并按配置中对应子系统的首个密钥签发一条 Authorization: sysKey 调试头。
func main() {
	clientID := flag.String("client", "", "目标子系统 client_id（必填）")
	userID := flag.Int("uid", 0, "代操作的用户 ID（必填）")
	productKey := flag.String("pk", "test", "目标产品 X-Product-Key")
	deviceCode := flag.String("dc", "", "可选设备码，留空时由服务端默认回填 internal:<client>")
	ttl := flag.Duration("ttl", 5*time.Minute, "令牌有效期（不得超过 internal_auth.max_ttl）")
	cfg := conf.NewConfig()

	if isProductionEnv(cfg.Server.Env) {
		log.Fatal("cmd/syskey is disabled in production environment")
	}
	client, ok := findClient(cfg.InternalAuth.Clients, strings.TrimSpace(*clientID))
	if !ok {
		log.Fatalf("internal client %q not found in config", *clientID)
	}
	if len(client.Secrets) == 0 || strings.TrimSpace(client.Secrets[0]) == "" {
		log.Fatalf("internal client %q has no secret configured", client.ClientID)
	}
	token, err := internalauth.Sign(internalauth.SignInput{
		ClientID:   client.ClientID,
		Secret:     client.Secrets[0],
		UserID:     *userID,
		ProductKey: *productKey,
		DeviceCode: *deviceCode,
		TTL:        *ttl,
	})
	if err != nil {
		log.Fatalf("sign sysKey token failed: %v", err)
	}
	fmt.Printf("Authorization: sysKey %s\n", token)
}

// isProductionEnv 判断当前配置是否为生产环境。
func isProductionEnv(env string) bool {
	normalized := strings.ToLower(strings.TrimSpace(env))
	return normalized == "prod" || normalized == "production"
}

// findClient 在配置列表中按 client_id 查找目标子系统定义。
func findClient(clients []conf.InternalClient, target string) (conf.InternalClient, bool) {
	for _, c := range clients {
		if strings.TrimSpace(c.ClientID) == target && target != "" {
			return c, true
		}
	}
	return conf.InternalClient{}, false
}
