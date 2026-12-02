package api

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(func(fld reflect.StructField) string {
			for _, key := range []string{"json", "form", "uri", "header"} {
				if name := tagName(fld.Tag.Get(key)); name != "" {
					return name
				}
			}
			return fld.Name
		})
	}
}

func formatBindError(err error) string {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return err.Error()
	}

	msgs := make([]string, 0, len(ve))
	for _, fe := range ve {
		field := fe.Field()
		switch fe.Tag() {
		case "required":
			msgs = append(msgs, fmt.Sprintf("%s 为必填项", field))
		case "min":
			msgs = append(msgs, fmt.Sprintf("%s 不能小于 %s", field, fe.Param()))
		case "max":
			msgs = append(msgs, fmt.Sprintf("%s 不能大于 %s", field, fe.Param()))
		case "oneof":
			msgs = append(msgs, fmt.Sprintf("%s 必须是 [%s] 之一", field, fe.Param()))
		case "url":
			msgs = append(msgs, fmt.Sprintf("%s 必须是合法的 URL", field))
		default:
			msgs = append(msgs, fmt.Sprintf("%s 参数校验失败(%s)", field, fe.Tag()))
		}
	}
	return strings.Join(msgs, "; ")
}
