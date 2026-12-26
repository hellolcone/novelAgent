// Package validator 提供基于结构体 validate tag 的统一请求参数清洗（Trim）与格式校验器，
// 在 gateway.go 中通过 httpx.SetValidator 全局注册，所有 httpx.Parse(r, &req) 自动生效。
//
// 支持的 tag 指令（逗号分隔，始终先执行 trim 再执行其余校验）：
//   - trim           : 对 string（或 []string 各元素）执行 strings.TrimSpace 并原位回写
//   - required       : string 非空；[]string 长度 > 0；整数 > 0
//   - max=N          : string 按 Unicode 字符数上限（与 PG VARCHAR(N) 对齐）；[]string 元素个数上限；整数上限
//   - min=N          : string 按 Unicode 字符数下限；[]string 元素个数下限；整数下限
//   - nodekey        : string（非空时）匹配 ^[a-zA-Z0-9_-]+$
//   - oneof=a|b|c    : string（非空时）必须命中枚举集合之一
//   - item_max=N     : []string 每个元素的 Unicode 字符数上限
//   - item_nodekey   : []string 每个元素非空且匹配 ^[a-zA-Z0-9_-]+$
package validator

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"novelagent/common/strx"
)

var nodeKeyRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// RequestValidator 实现 go-zero httpx.Validator 接口。
type RequestValidator struct{}

// New 创建全局请求参数校验器实例。
func New() *RequestValidator {
	return &RequestValidator{}
}

// Validate 对 httpx.Parse 解析后的请求结构体执行按需 Trim 与规则校验。
func (v *RequestValidator) Validate(_ *http.Request, data any) error {
	if data == nil {
		return nil
	}
	rv := reflect.ValueOf(data)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}
	return validateStruct(rv)
}

func validateStruct(rv reflect.Value) error {
	rt := rv.Type()
	for i := 0; i < rv.NumField(); i++ {
		sf := rt.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := rv.Field(i)

		// 递归校验嵌套结构体（跳过 time.Time 等非业务嵌套，当前请求体均为扁平或简单嵌套）
		if fv.Kind() == reflect.Struct && sf.Anonymous {
			if err := validateStruct(fv); err != nil {
				return err
			}
			continue
		}

		tag := strings.TrimSpace(sf.Tag.Get("validate"))
		if tag == "" {
			continue
		}
		rules := splitRules(tag)
		if hasRule(rules, "trim") {
			applyTrim(fv)
		}
		for _, rule := range rules {
			if rule == "" || rule == "trim" {
				continue
			}
			if err := applyRule(sf.Name, fv, rule); err != nil {
				return err
			}
		}
	}
	return nil
}

func splitRules(tag string) []string {
	parts := strings.Split(tag, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasRule(rules []string, target string) bool {
	for _, r := range rules {
		if r == target {
			return true
		}
	}
	return false
}

func applyTrim(fv reflect.Value) {
	if !fv.CanSet() {
		return
	}
	switch fv.Kind() {
	case reflect.String:
		fv.SetString(strings.TrimSpace(fv.String()))
	case reflect.Slice:
		if fv.Type().Elem().Kind() == reflect.String {
			for i := 0; i < fv.Len(); i++ {
				elem := fv.Index(i)
				elem.SetString(strings.TrimSpace(elem.String()))
			}
		}
	}
}

func applyRule(fieldName string, fv reflect.Value, rule string) error {
	key, arg, hasArg := strings.Cut(rule, "=")
	switch key {
	case "required":
		return checkRequired(fieldName, fv)
	case "max":
		if !hasArg {
			return fmt.Errorf("invalid max rule on %s", fieldName)
		}
		limit, err := strconv.Atoi(arg)
		if err != nil {
			return fmt.Errorf("invalid max value on %s: %w", fieldName, err)
		}
		return checkMax(fieldName, fv, limit)
	case "min":
		if !hasArg {
			return fmt.Errorf("invalid min rule on %s", fieldName)
		}
		limit, err := strconv.Atoi(arg)
		if err != nil {
			return fmt.Errorf("invalid min value on %s: %w", fieldName, err)
		}
		return checkMin(fieldName, fv, limit)
	case "nodekey":
		if fv.Kind() == reflect.String {
			s := fv.String()
			if s != "" && !nodeKeyRe.MatchString(s) {
				return fmt.Errorf("field %s must match ^[a-zA-Z0-9_-]+$", fieldName)
			}
		}
		return nil
	case "oneof":
		if !hasArg {
			return fmt.Errorf("invalid oneof rule on %s", fieldName)
		}
		if fv.Kind() == reflect.String {
			s := fv.String()
			if s == "" {
				return nil
			}
			for _, allowed := range strings.Split(arg, "|") {
				if s == allowed {
					return nil
				}
			}
			return fmt.Errorf("field %s value %q not in [%s]", fieldName, s, arg)
		}
		return nil
	case "item_max":
		if !hasArg {
			return fmt.Errorf("invalid item_max rule on %s", fieldName)
		}
		limit, err := strconv.Atoi(arg)
		if err != nil {
			return fmt.Errorf("invalid item_max value on %s: %w", fieldName, err)
		}
		if fv.Kind() == reflect.Slice && fv.Type().Elem().Kind() == reflect.String {
			for i := 0; i < fv.Len(); i++ {
				if !strx.WithinRunes(fv.Index(i).String(), limit) {
					return fmt.Errorf("field %s[%d] exceeds max runes %d", fieldName, i, limit)
				}
			}
		}
		return nil
	case "item_nodekey":
		if fv.Kind() == reflect.Slice && fv.Type().Elem().Kind() == reflect.String {
			for i := 0; i < fv.Len(); i++ {
				s := fv.Index(i).String()
				if s == "" || !nodeKeyRe.MatchString(s) {
					return fmt.Errorf("field %s[%d] must be a valid node key", fieldName, i)
				}
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown validate rule %q on %s", rule, fieldName)
	}
}

func checkRequired(fieldName string, fv reflect.Value) error {
	switch fv.Kind() {
	case reflect.String:
		if fv.String() == "" {
			return fmt.Errorf("field %s is required", fieldName)
		}
	case reflect.Slice:
		if fv.Len() == 0 {
			return fmt.Errorf("field %s must not be empty", fieldName)
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		if fv.Int() <= 0 {
			return fmt.Errorf("field %s must be positive", fieldName)
		}
	}
	return nil
}

func checkMax(fieldName string, fv reflect.Value, limit int) error {
	switch fv.Kind() {
	case reflect.String:
		if !strx.WithinRunes(fv.String(), limit) {
			return fmt.Errorf("field %s exceeds max runes %d", fieldName, limit)
		}
	case reflect.Slice:
		if fv.Len() > limit {
			return fmt.Errorf("field %s exceeds max items %d", fieldName, limit)
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		if fv.Int() > int64(limit) {
			return fmt.Errorf("field %s exceeds max value %d", fieldName, limit)
		}
	}
	return nil
}

func checkMin(fieldName string, fv reflect.Value, limit int) error {
	switch fv.Kind() {
	case reflect.String:
		if utf8.RuneCountInString(fv.String()) < limit {
			return fmt.Errorf("field %s shorter than min runes %d", fieldName, limit)
		}
	case reflect.Slice:
		if fv.Len() < limit {
			return fmt.Errorf("field %s fewer than min items %d", fieldName, limit)
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		if fv.Int() < int64(limit) {
			return fmt.Errorf("field %s less than min value %d", fieldName, limit)
		}
	}
	return nil
}
