package model_template_kotlin

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"
	"text/template"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed model/enum.kt.tmpl
var modelEnumKotlinTemplate string

func NewModelEnumKotlinGenerator(registry types.Registry) (templates.KotlinGenFunc, error) {
	tmpl, err := template.
		New("package__enum_kotlin").
		Funcs(templates.NewTemplateFuncs(registry, template.FuncMap{
			"GetPkgName": func() string {
				return registry.GetKotlinPkgRoot() + ".model"
			},
			"GetObjModelFilename": GetKotlinModelFilename,
			"GetFieldType": func(field types.Field) string {
				return getKotlinType(field, registry)
			},
			"GetFieldDerefType": func(field types.Field) string {
				return getKotlinDerefType(field, registry)
			},
			"GetEnumValueType": func(e types.Enum) string {
				if e.Type == types.FieldTypeString {
					return "String"
				}
				if e.Type == types.FieldTypeInt64 {
					return "Long"
				}
				return "Int"
			},
			"IsStringEnum": func(e types.Enum) bool { return e.Type == types.FieldTypeString },
			"IsLongEnum":   func(e types.Enum) bool { return e.Type == types.FieldTypeInt64 },
			"FmtEnumValue": func(e types.Enum, v string) string {
				return fmtKotlinEnumValue(e, v)
			},
			"FmtEnumValueName": func(e types.Enum, v string) string {
				if e.Type != types.FieldTypeString {
					nameSplit := strings.Split(string(v), "=")
					return utils.UCC(strings.TrimSpace(nameSplit[0]))
				}
				return utils.UCC(v)
			},
		})).
		Parse(modelEnumKotlinTemplate)

	return func(ctx templates.KotlinTemplateContext) ([]byte, error) {
		var buf bytes.Buffer
		err = tmpl.Execute(&buf, ctx)
		return tidyKotlinFile(buf.Bytes()), err
	}, err
}

func fmtKotlinEnumValue(e types.Enum, v string) string {
	if e.Type == types.FieldTypeString {
		return strings.ReplaceAll(strconv.Quote(v), "$", "\\$")
	}
	if e.Type != types.FieldTypeString {
		nameSplit := strings.Split(v, "=")
		value := strings.TrimSpace(nameSplit[len(nameSplit)-1])
		if e.Type == types.FieldTypeInt64 {
			if value == "-9223372036854775808" {
				return "Long.MIN_VALUE"
			}
			return value + "L"
		}
		return value
	}
	return v
}
