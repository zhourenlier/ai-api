package conf

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var urlTemplateVarPattern = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

// ResolveURLTemplate 使用运行时变量与配置文件 url_vars 替换 URL 模板中的 {var_name} 占位符并校验最终合法性。
func ResolveURLTemplate(raw string, urlVars map[string]string, runtimeVars map[string]string) (string, error) {
	tpl := strings.TrimSpace(raw)
	if tpl == "" {
		return "", nil
	}
	var missingVar string
	resolved := urlTemplateVarPattern.ReplaceAllStringFunc(tpl, func(token string) string {
		name := token[1 : len(token)-1]
		if runtimeVars != nil {
			if val, ok := runtimeVars[name]; ok && strings.TrimSpace(val) != "" {
				return strings.TrimRight(strings.TrimSpace(val), "/")
			}
		}
		if urlVars != nil {
			if val, ok := urlVars[name]; ok && strings.TrimSpace(val) != "" {
				return strings.TrimRight(strings.TrimSpace(val), "/")
			}
		}
		if missingVar == "" {
			missingVar = name
		}
		return token
	})
	if missingVar != "" {
		return "", fmt.Errorf("url variable {%s} is not configured in url_vars", missingVar)
	}
	parsed, err := url.Parse(resolved)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("resolved url %q is not a valid http/https address", resolved)
	}
	return resolved, nil
}

// ValidateURLTemplateSyntax 校验后台配置的 URL 模板语法是否合法（支持完整 http/https 或以 {var_name} 开头）。
func ValidateURLTemplateSyntax(raw string) error {
	tpl := strings.TrimSpace(raw)
	if tpl == "" {
		return fmt.Errorf("url template is empty")
	}
	probe := tpl
	if strings.HasPrefix(probe, "{") {
		end := strings.Index(probe, "}")
		if end <= 1 {
			return fmt.Errorf("invalid url variable syntax")
		}
		varName := probe[1:end]
		if !urlTemplateVarPattern.MatchString("{" + varName + "}") {
			return fmt.Errorf("invalid url variable name %q", varName)
		}
		probe = "https://placeholder.local" + probe[end+1:]
	}
	probe = urlTemplateVarPattern.ReplaceAllString(probe, "sample")
	if strings.ContainsAny(probe, "{}") {
		return fmt.Errorf("unclosed braces in url template")
	}
	parsed, err := url.Parse(probe)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("url must be a valid http/https address or start with {var_name}")
	}
	return nil
}
