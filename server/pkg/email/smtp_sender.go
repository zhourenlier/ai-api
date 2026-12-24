package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
)

// SMTPSender 基于 Go 标准库实现 SMTP 邮件下发通道，支持 465 隐式 SSL/TLS 与 587 STARTTLS。
type SMTPSender struct {
	cfg            conf.EmailSMTP
	renderer       *TemplateRenderer
	logger         *slog.Logger
	logCodeEnabled bool
}

// NewSMTPSender 按 SMTP 配置构造真实发信通道实例，超时默认回退至 10 秒。
func NewSMTPSender(cfg conf.Email, logger *slog.Logger) *SMTPSender {
	if logger == nil {
		logger = slog.Default()
	}
	smtpCfg := cfg.SMTP
	if smtpCfg.Timeout <= 0 {
		smtpCfg.Timeout = 10 * time.Second
	}
	return &SMTPSender{
		cfg:            smtpCfg,
		renderer:       NewTemplateRenderer(cfg),
		logger:         logger,
		logCodeEnabled: cfg.IsLogCodeEnabled(),
	}
}

// Send 校验载荷并通过配置的 SMTP 服务器投递验证码邮件；5xx 永久拒信返回 ErrProviderRejected。
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	addr := strings.ToLower(strings.TrimSpace(msg.Email))
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	code := strings.TrimSpace(msg.Code)
	if addr == "" || !sharedmodel.IsValidEmailScene(scene) || code == "" {
		return fmt.Errorf("%w: email, valid scene, and code are required", ErrInvalidMessage)
	}
	if s.cfg.Host == "" || s.cfg.Port <= 0 {
		return fmt.Errorf("%w: smtp host and port are required", ErrInvalidMessage)
	}

	envelopeFrom, fromHeader, err := resolveSMTPFrom(s.cfg.From, s.cfg.Username)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidMessage, err)
	}
	rendered, err := s.renderer.Render(msg)
	if err != nil {
		return fmt.Errorf("render email template: %w", err)
	}
	rawMsg := buildMIMEPackage(fromHeader, addr, rendered.Subject, rendered.HTMLBody)

	if err := s.deliver(ctx, envelopeFrom, addr, rawMsg); err != nil {
		return classifySMTPError(err)
	}

	loggedCode := "[MASKED]"
	if s.logCodeEnabled {
		loggedCode = code
	}
	s.logger.Info("email.code.dispatched",
		"provider", conf.EmailProviderSMTP,
		"smtp_host", s.cfg.Host,
		"message_id", msg.MessageID,
		"product_id", msg.ProductID,
		"product_key", msg.ProductKey,
		"scene", scene,
		"email", addr,
		"code", loggedCode,
		"expire_seconds", msg.ExpireSeconds,
	)
	return nil
}

// deliver 建立带超时控制的 SMTP 连接（隐式 TLS 或 STARTTLS），执行认证并投递完整 MIME 邮件。
func (s *SMTPSender) deliver(ctx context.Context, fromAddr, toAddr string, body []byte) error {
	client, conn, err := dialSMTPClient(ctx, s.cfg)
	if err != nil {
		return err
	}
	defer func() {
		_ = client.Close()
		_ = conn.Close()
	}()

	if s.cfg.Username != "" {
		auth := smtp.PlainAuth(s.cfg.Identity, s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(toAddr); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data open: %w", err)
	}
	if _, err := writer.Write(body); err != nil {
		_ = writer.Close()
		return fmt.Errorf("smtp data write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("smtp data close: %w", err)
	}
	_ = client.Quit()
	return nil
}

// dialSMTPClient 按配置选择隐式 SSL/TLS 直连或明文建连后升级 STARTTLS，并绑定读写截止时间。
func dialSMTPClient(ctx context.Context, cfg conf.EmailSMTP) (*smtp.Client, net.Conn, error) {
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: cfg.Timeout}
	tlsCfg := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}

	var (
		conn net.Conn
		err  error
	)
	if cfg.TLS {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("smtp dial %s: %w", address, err)
	}

	deadline := time.Now().Add(cfg.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("smtp handshake: %w", err)
	}
	if !cfg.TLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				_ = client.Close()
				_ = conn.Close()
				return nil, nil, fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}
	return client, conn, nil
}

// resolveSMTPFrom 解析发件人地址：返回纯邮箱作为 SMTP MAIL FROM 信封地址与 RFC 2047 编码后的 From 头。
func resolveSMTPFrom(rawFrom, fallbackUsername string) (envelope string, header string, err error) {
	candidate := strings.TrimSpace(rawFrom)
	if candidate == "" {
		candidate = strings.TrimSpace(fallbackUsername)
	}
	if candidate == "" {
		return "", "", errors.New("smtp from or username is required")
	}
	parsed, err := mail.ParseAddress(candidate)
	if err != nil {
		return "", "", fmt.Errorf("invalid smtp from address %q: %w", candidate, err)
	}
	envelope = strings.TrimSpace(parsed.Address)
	if parsed.Name == "" {
		return envelope, envelope, nil
	}
	encodedName := mime.BEncoding.Encode("utf-8", parsed.Name)
	return envelope, fmt.Sprintf("%s <%s>", encodedName, envelope), nil
}

// buildMIMEPackage 按 RFC 5322 / RFC 2047 封装邮件头与渲染后的 UTF-8 HTML 正文。
func buildMIMEPackage(fromHeader, toAddr, subject, htmlBody string) []byte {
	encodedSubject := mime.BEncoding.Encode("utf-8", subject)
	var sb strings.Builder
	sb.WriteString("From: " + fromHeader + "\r\n")
	sb.WriteString("To: " + toAddr + "\r\n")
	sb.WriteString("Subject: " + encodedSubject + "\r\n")
	sb.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	sb.WriteString("MIME-Version: 1.0\r\n")
	sb.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	sb.WriteString("\r\n")
	sb.WriteString(htmlBody)
	return []byte(sb.String())
}

// classifySMTPError 区分 SMTP 5xx 永久拒信（转死信）与网络/4xx 临时异常（允许队列重试）。
func classifySMTPError(err error) error {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) && protoErr.Code >= 500 && protoErr.Code < 600 {
		return fmt.Errorf("%w: %v", ErrProviderRejected, err)
	}
	return err
}
