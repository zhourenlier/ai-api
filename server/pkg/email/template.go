package email

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	texttemplate "text/template"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
)

//go:embed templates/*.html
var embeddedTemplates embed.FS

// TemplateData 描述渲染验证码邮件主题与 HTML 正文时可用的标准上下文变量。
type TemplateData struct {
	BrandName     string
	ProductKey    string
	Scene         string
	ActionText    string
	Code          string
	ExpireMinutes int
	Email         string
	Year          int
}

// RenderedEmail 保存单封邮件模板渲染后的纯文本主题与 HTML 正文。
type RenderedEmail struct {
	Subject  string
	HTMLBody string
}

// TemplateRenderer 负责加载并渲染邮件验证码 HTML 模板，支持外部目录热覆盖与内置模板兜底。
type TemplateRenderer struct {
	brandName   string
	templateDir string
}

// NewTemplateRenderer 按邮件配置构造模板渲染器；未显式设置 BrandName 时自动从 smtp.from 提取显示名。
func NewTemplateRenderer(cfg conf.Email) *TemplateRenderer {
	return &TemplateRenderer{
		brandName:   resolveBrandName(cfg.BrandName, cfg.SMTP.From),
		templateDir: strings.TrimSpace(cfg.TemplateDir),
	}
}

// Render 按消息场景加载对应 `<scene>.html` 模板并安全渲染出主题与 HTML 正文。
func (r *TemplateRenderer) Render(msg Message) (RenderedEmail, error) {
	scene := strings.ToLower(strings.TrimSpace(msg.Scene))
	if !sharedmodel.IsValidEmailScene(scene) {
		return RenderedEmail{}, fmt.Errorf("%w: unsupported email scene %q", ErrInvalidMessage, msg.Scene)
	}
	rawTemplate, err := r.loadRawTemplate(scene)
	if err != nil {
		return RenderedEmail{}, err
	}

	data := buildTemplateData(r.brandName, msg, scene)
	subjectTpl, bodyTpl := splitSubjectDirective(rawTemplate)

	subject, err := renderSubject(subjectTpl, data)
	if err != nil {
		return RenderedEmail{}, fmt.Errorf("render email subject: %w", err)
	}
	htmlBody, err := renderHTMLBody(scene, bodyTpl, data)
	if err != nil {
		return RenderedEmail{}, fmt.Errorf("render email html body: %w", err)
	}
	return RenderedEmail{
		Subject:  subject,
		HTMLBody: htmlBody,
	}, nil
}

// loadRawTemplate 优先从外部 template_dir 读取 `<scene>.html`，不存在时回退读取内置 embed 模板。
func (r *TemplateRenderer) loadRawTemplate(scene string) (string, error) {
	fileName := scene + ".html"
	if r.templateDir != "" {
		overridePath := filepath.Join(r.templateDir, fileName)
		if data, err := os.ReadFile(overridePath); err == nil {
			return string(data), nil
		}
	}
	embeddedPath := "templates/" + fileName
	data, err := embeddedTemplates.ReadFile(embeddedPath)
	if err != nil {
		return "", fmt.Errorf("load embedded email template %q: %w", embeddedPath, err)
	}
	return string(data), nil
}

// buildTemplateData 组装模板渲染所需的标准化数据变量并补齐默认有效分钟数。
func buildTemplateData(brandName string, msg Message, scene string) TemplateData {
	minutes := msg.ExpireSeconds / 60
	if minutes <= 0 {
		minutes = 10
	}
	actionText := "登录验证"
	if scene == sharedmodel.EmailSceneBind {
		actionText = "绑定邮箱验证"
	}
	return TemplateData{
		BrandName:     brandName,
		ProductKey:    strings.TrimSpace(msg.ProductKey),
		Scene:         scene,
		ActionText:    actionText,
		Code:          strings.TrimSpace(msg.Code),
		ExpireMinutes: minutes,
		Email:         strings.ToLower(strings.TrimSpace(msg.Email)),
		Year:          time.Now().Year(),
	}
}

// resolveBrandName 解析邮件模板使用的品牌名：优先取 email.brand_name，其次提取 smtp.from 显示名，最后回退默认名称。
func resolveBrandName(configured, rawFrom string) string {
	if name := strings.TrimSpace(configured); name != "" {
		return name
	}
	if rawFrom != "" {
		if parsed, err := mail.ParseAddress(strings.TrimSpace(rawFrom)); err == nil && strings.TrimSpace(parsed.Name) != "" {
			return strings.TrimSpace(parsed.Name)
		}
	}
	return "系统通知"
}

// splitSubjectDirective 提取模板首行 `<!-- subject: ... -->` 主题指令并返回剩余正文模板。
func splitSubjectDirective(raw string) (subjectTpl string, bodyTpl string) {
	trimmed := strings.TrimLeft(raw, "\ufeff")
	firstLine, rest, hasNewline := strings.Cut(trimmed, "\n")
	line := strings.TrimSpace(firstLine)
	if strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "<!--"), "-->"))
		if strings.HasPrefix(strings.ToLower(inner), "subject:") {
			subjectTpl = strings.TrimSpace(inner[len("subject:"):])
			if hasNewline {
				return subjectTpl, rest
			}
			return subjectTpl, ""
		}
	}
	return "", trimmed
}

// renderSubject 使用 text/template 渲染纯文本邮件主题，未声明自定义主题时使用标准默认格式。
func renderSubject(subjectTpl string, data TemplateData) (string, error) {
	if strings.TrimSpace(subjectTpl) == "" {
		return fmt.Sprintf("【%s】%s验证码：%s", data.BrandName, data.ActionText, data.Code), nil
	}
	tpl, err := texttemplate.New("subject").Parse(subjectTpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(buf.String(), "\r", ""), "\n", "")), nil
}

// renderHTMLBody 使用 html/template 安全渲染邮件 HTML 正文，自动转义变量防止 HTML 注入。
func renderHTMLBody(name, bodyTpl string, data TemplateData) (string, error) {
	tpl, err := template.New(name).Parse(bodyTpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
