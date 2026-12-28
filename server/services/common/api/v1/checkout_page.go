package v1

import (
	"bytes"
	"html/template"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	commonmodel "project.com/services/common/model"
	"project.com/services/common/templates"
)

// CheckoutPageHandler 负责渲染跨产品轻量公共收银台与支付回执 HTML 页面（页面内数据全部请求 services/api）。
type CheckoutPageHandler struct {
	config *conf.Configs
	tmpl   *template.Template
}

// NewCheckoutPageHandler 初始化并解析内嵌公共支付页 HTML 模板。
func NewCheckoutPageHandler(config *conf.Configs) (*CheckoutPageHandler, error) {
	tmpl, err := templates.ParseCheckoutTemplate()
	if err != nil {
		return nil, err
	}
	return &CheckoutPageHandler{config: config, tmpl: tmpl}, nil
}

// Render 渲染 GET /pay/:product_key/:order_no 公共支付与同步回跳页面，仅注入基础上下文不执行业务库查询。
func (h *CheckoutPageHandler) Render(ctx *gin.Context) {
	productKey := strings.TrimSpace(ctx.Param("product_key"))
	orderNo := strings.TrimSpace(ctx.Param("order_no"))
	if productKey == "" || orderNo == "" {
		ctx.String(http.StatusBadRequest, "invalid checkout url")
		return
	}
	returning := strings.TrimSpace(ctx.Query("returning")) == "1" ||
		strings.TrimSpace(ctx.Query("out_trade_no")) != "" ||
		strings.TrimSpace(ctx.Query("trade_no")) != ""
	view := commonmodel.CheckoutPageView{
		APIBaseURL: strings.TrimRight(h.resolveURLVar("api_url", "http://127.0.0.1:8000"), "/"),
		ProductKey: productKey,
		OrderNo:    orderNo,
		PayToken:   strings.TrimSpace(ctx.Query("token")),
		Returning:  returning,
	}
	var buf bytes.Buffer
	if err := h.tmpl.Execute(&buf, view); err != nil {
		ctx.String(http.StatusInternalServerError, "render checkout page failed")
		return
	}
	ctx.Header("Cache-Control", "no-store, max-age=0")
	ctx.Header("Referrer-Policy", "origin")
	ctx.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
}

// resolveURLVar 从配置 url_vars 读取指定公网地址变量，缺失时返回本地开发默认值。
func (h *CheckoutPageHandler) resolveURLVar(key, fallback string) string {
	if h.config != nil && len(h.config.URLVars) > 0 {
		if val := strings.TrimSpace(h.config.URLVars[key]); val != "" {
			return val
		}
	}
	return fallback
}
