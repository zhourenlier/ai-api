// Command outbox 提供主库失败兜底 Outbox 的统计与死信重放运维能力（历史清理请使用 worker -run-once=housekeeping:outbox_sent）。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"project.com/conf"
	defaultdata "project.com/data/default"
)

// main 解析子命令（stats / requeue）并连接主库执行对应 Outbox 运维操作。
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: outbox <stats|requeue> [flags]")
		os.Exit(2)
	}
	subcommand := os.Args[1]
	os.Args = append([]string{os.Args[0]}, os.Args[2:]...)

	productID := flag.Int("product-id", 0, "按指定产品 ID 过滤")
	recordID := flag.Int("id", 0, "requeue 指定单条 Outbox 记录 ID")
	statusFilter := flag.String("status", "", "requeue 批量状态过滤（支持 dead）")
	loaded := conf.NewConfig()

	ctx := context.Background()
	master, cleanup, err := defaultdata.NewData(loaded)
	if err != nil {
		log.Fatalf("open master database: %v", err)
	}
	defer cleanup()

	outboxProvider := defaultdata.NewOutboxEventProvider(master)
	productProvider := defaultdata.NewProductProvider(master)

	switch subcommand {
	case "stats":
		if err := runStats(ctx, outboxProvider, productProvider, *productID); err != nil {
			log.Fatalf("outbox stats failed: %v", err)
		}
	case "requeue":
		if err := runRequeue(ctx, outboxProvider, *recordID, *statusFilter, *productID); err != nil {
			log.Fatalf("outbox requeue failed: %v", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (expected stats|requeue; for purge use worker -run-once=housekeeping:outbox_sent)\n", subcommand)
		os.Exit(2)
	}
}

// runStats 输出主库 Outbox 按产品 ID 与失败来源分组的待发送和死信统计，并关联展示产品名称。
func runStats(ctx context.Context, outbox *defaultdata.OutboxEventProvider, products *defaultdata.ProductProvider, productID int) error {
	var pidPtr *int
	if productID > 0 {
		pidPtr = &productID
	}
	groups, err := outbox.Stats(ctx, pidPtr)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		fmt.Println("outbox is empty")
		return nil
	}
	for _, group := range groups {
		label := "platform"
		if group.ProductID != nil {
			label = fmt.Sprintf("product#%d", *group.ProductID)
			if prod, err := products.GetByID(ctx, *group.ProductID); err == nil {
				label = fmt.Sprintf("product#%d(%s/%s)", prod.ID, prod.ProductKey, prod.Name)
			}
		}
		oldest := "-"
		if group.OldestPending != nil {
			oldest = fmt.Sprintf("%s (age=%s)", group.OldestPending.Format(time.RFC3339), time.Since(*group.OldestPending).Round(time.Second))
		}
		fmt.Printf("%s\tsource=%s\tpending=%d\tdead=%d\toldest_pending=%s\n", label, group.Source, group.PendingCount, group.DeadCount, oldest)
	}
	return nil
}

// runRequeue 按单条 ID 或按 dead 状态将死信 Outbox 记录重置为 pending 重新补发。
func runRequeue(ctx context.Context, outbox *defaultdata.OutboxEventProvider, recordID int, statusFilter string, productID int) error {
	if recordID > 0 {
		affected, err := outbox.RequeueByID(ctx, recordID)
		if err != nil {
			return err
		}
		fmt.Printf("requeued outbox id=%d affected=%d\n", recordID, affected)
		return nil
	}
	if statusFilter != "dead" {
		return fmt.Errorf("requeue requires --id=<id> or --status=dead")
	}
	var pidPtr *int
	if productID > 0 {
		pidPtr = &productID
	}
	affected, err := outbox.RequeueDead(ctx, pidPtr)
	if err != nil {
		return err
	}
	fmt.Printf("requeued dead outbox records affected=%d\n", affected)
	return nil
}
