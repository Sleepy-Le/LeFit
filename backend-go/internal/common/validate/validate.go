package validate

import (
	"reflect"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/locales/zh"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	zhtranslations "github.com/go-playground/validator/v10/translations/zh"

	"lefit/backend/internal/common/apperr"
)

var trans ut.Translator

func init() {
	locale := zh.New()
	uni := ut.New(locale, locale)
	trans, _ = uni.GetTranslator("zh")

	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		panic("gin binding validator engine is not *validator.Validate")
	}
	v.SetTagName("validate")
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return field.Name
		}
		return name
	})
	if err := zhtranslations.RegisterDefaultTranslations(v, trans); err != nil {
		panic(err)
	}
}

func Fields(err error) []apperr.FieldError {
	verrs, ok := err.(validator.ValidationErrors)
	if !ok {
		return nil
	}
	fields := make([]apperr.FieldError, 0, len(verrs))
	for _, fe := range verrs {
		msg := fe.Error()
		if trans != nil {
			msg = fe.Translate(trans)
		}
		fields = append(fields, apperr.FieldError{Field: fe.Field(), Message: msg})
	}
	return fields
}

func InvalidInput(err error) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields(Fields(err))
}
