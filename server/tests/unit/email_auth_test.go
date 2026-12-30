package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/email"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
)

func TestEmailValidationAndLowercaseNormalization(t *testing.T) {
	addr, msg := sharedmodel.ValidateEmail("  User.Name+Test@Example.COM ")
	if msg != "" {
		t.Fatalf("expected valid email, got error: %s", msg)
	}
	if addr != "user.name+test@example.com" {
		t.Fatalf("expected lowercased email, got %q", addr)
	}
	if _, errMsg := sharedmodel.ValidateEmail("invalid-email"); errMsg == "" {
		t.Fatalf("expected invalid email error")
	}
	scene, sceneMsg := sharedmodel.ValidateEmailScene(" BIND ")
	if sceneMsg != "" || scene != sharedmodel.EmailSceneBind {
		t.Fatalf("expected bind scene, got %q err=%q", scene, sceneMsg)
	}
	if _, badScene := sharedmodel.ValidateEmailScene("register"); badScene == "" {
		t.Fatalf("expected unsupported scene error for register")
	}
}

func TestEmailQueueTopologyAndRouting(t *testing.T) {
	topology := messaging.BuildTopology(conf.RabbitMQ{Prefix: "demo"})
	if len(topology.AllQueues()) != 5 {
		t.Fatalf("expected 5 queues (platform/product/sms/email/points), got %d", len(topology.AllQueues()))
	}
	spec, ok := topology.QueueByName("email")
	if !ok {
		t.Fatalf("expected email queue spec to exist")
	}
	if spec.WorkQueue != "demo.email.worker" || spec.BindingKey != "email.#" {
		t.Fatalf("unexpected email queue spec: %+v", spec)
	}
	routingKey, err := messaging.BuildRoutingKey(messaging.EventEmailSendRequested, sharedmodel.ProductQueueModeShared, "test")
	if err != nil {
		t.Fatalf("BuildRoutingKey error: %v", err)
	}
	if routingKey != messaging.EventEmailSendRequested {
		t.Fatalf("expected %q, got %q", messaging.EventEmailSendRequested, routingKey)
	}
}

func TestEmailLogSenderAndWorkerHandler(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	sender := email.NewLogSender(logger, true)
	metrics := observability.NewMetrics()
	handler := handlers.NewEmailSendHandler(sender, metrics, logger)

	rawPayload, _ := json.Marshal(messaging.EmailSendPayload{
		ProductKey:    "test",
		Email:         "Demo@Example.com",
		Scene:         sharedmodel.EmailSceneLogin,
		Code:          "654321",
		ExpireSeconds: 600,
	})
	event := messaging.Event{
		ID:            "evt-email-1",
		Type:          messaging.EventEmailSendRequested,
		Version:       1,
		OccurredAt:    time.Now(),
		CorrelationID: "req-1",
		ProductID:     1,
		Payload:       rawPayload,
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("event.Validate error: %v", err)
	}
	if err := handler.Handle(context.Background(), event); err != nil {
		t.Fatalf("handler.Handle error: %v", err)
	}
	logged := buf.String()
	if !strings.Contains(logged, "email.code.dispatched") || !strings.Contains(logged, "654321") || !strings.Contains(logged, "demo@example.com") {
		t.Fatalf("expected dispatched email log with code, got: %s", logged)
	}
	if got := metrics.Snapshot()[string(observability.EmailDispatched)]; got != 1 {
		t.Fatalf("expected EmailDispatched=1, got %d", got)
	}

	// 非法载荷应归类为永久错误直接转入死信队列
	badEvent := event
	badEvent.Payload = json.RawMessage(`{"email":"","scene":"bad","code":""}`)
	err := handler.Handle(context.Background(), badEvent)
	if err == nil || !consumer.IsPermanent(err) {
		t.Fatalf("expected permanent error for invalid email payload, got %v", err)
	}
}

func TestSMTPSenderConfigValidation(t *testing.T) {
	sender := email.NewFromConfig(conf.Email{
		Provider: conf.EmailProviderSMTP,
		SMTP:     conf.EmailSMTP{Host: "", Port: 465, TLS: true},
	}, slog.Default())
	err := sender.Send(context.Background(), email.Message{
		MessageID: "email-evt-smtp-1",
		Email:     "alice@example.com",
		Scene:     sharedmodel.EmailSceneLogin,
		Code:      "654321",
	})
	if !email.IsPermanent(err) {
		t.Fatalf("expected permanent error when smtp host is empty, got %v", err)
	}

	badFromSender := email.NewFromConfig(conf.Email{
		Provider: conf.EmailProviderSMTP,
		SMTP:     conf.EmailSMTP{Host: "smtp.example.com", Port: 465, TLS: true, From: "invalid-from-address"},
	}, slog.Default())
	err = badFromSender.Send(context.Background(), email.Message{
		MessageID: "email-evt-smtp-2",
		Email:     "alice@example.com",
		Scene:     sharedmodel.EmailSceneBind,
		Code:      "123456",
	})
	if !email.IsPermanent(err) {
		t.Fatalf("expected permanent error when smtp from is invalid, got %v", err)
	}
}

func TestEmailTemplateRenderer(t *testing.T) {
	// 1. 内置模板渲染 + 自动从 smtp.from 提取品牌名
	renderer := email.NewTemplateRenderer(conf.Email{
		SMTP: conf.EmailSMTP{From: "哔哔工具 <noreply@example.com>"},
	})
	loginMail, err := renderer.Render(email.Message{
		Email:         "user@example.com",
		Scene:         sharedmodel.EmailSceneLogin,
		Code:          "246810",
		ExpireSeconds: 600,
	})
	if err != nil {
		t.Fatalf("render embedded login template failed: %v", err)
	}
	if !strings.Contains(loginMail.Subject, "哔哔工具") || !strings.Contains(loginMail.Subject, "246810") {
		t.Fatalf("unexpected login subject: %q", loginMail.Subject)
	}
	if !strings.Contains(loginMail.HTMLBody, "246810") || !strings.Contains(loginMail.HTMLBody, "10 分钟") {
		t.Fatalf("unexpected login html body: %s", loginMail.HTMLBody)
	}

	bindMail, err := renderer.Render(email.Message{
		Email:         "user@example.com",
		Scene:         sharedmodel.EmailSceneBind,
		Code:          "135790",
		ExpireSeconds: 600,
	})
	if err != nil {
		t.Fatalf("render embedded bind template failed: %v", err)
	}
	if !strings.Contains(bindMail.Subject, "绑定邮箱验证码") || !strings.Contains(bindMail.HTMLBody, "135790") {
		t.Fatalf("unexpected bind email render: subject=%q", bindMail.Subject)
	}

	// 2. 外部 template_dir 覆盖模板与自定义 subject 指令
	tmpDir := t.TempDir()
	customTpl := "<!-- subject: [{{.BrandName}}] Custom {{.Code}} -->\n<p>Hello {{.Email}}, code={{.Code}}</p>"
	if writeErr := os.WriteFile(filepath.Join(tmpDir, "login.html"), []byte(customTpl), 0o600); writeErr != nil {
		t.Fatalf("write override template failed: %v", writeErr)
	}
	overrideRenderer := email.NewTemplateRenderer(conf.Email{
		BrandName:   "自定义品牌",
		TemplateDir: tmpDir,
	})
	customMail, err := overrideRenderer.Render(email.Message{
		Email:         "demo@example.com",
		Scene:         sharedmodel.EmailSceneLogin,
		Code:          "999888",
		ExpireSeconds: 300,
	})
	if err != nil {
		t.Fatalf("render override template failed: %v", err)
	}
	if customMail.Subject != "[自定义品牌] Custom 999888" {
		t.Fatalf("unexpected override subject: %q", customMail.Subject)
	}
	if !strings.Contains(customMail.HTMLBody, "code=999888") {
		t.Fatalf("unexpected override html body: %s", customMail.HTMLBody)
	}
}
