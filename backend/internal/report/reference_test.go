package report

import (
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"legacyscope/internal/model"
)

// reference returns the canonical form of a part of the report. It follows the
// table in docs/data-model.md and does not use encoding/json, so that it can
// check the real implementation.
func reference(v reflect.Value, indent string) string {
	list := func(open, close string, elements []string) string {
		if len(elements) == 0 {
			return open + close
		}
		return open + "\n" + indent + "  " + strings.Join(elements, ",\n"+indent+"  ") + "\n" + indent + close
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return "null"
		}
		return reference(v.Elem(), indent)
	case reflect.Struct:
		var fields []string
		for i := range v.NumField() {
			fields = append(fields, `"`+v.Type().Field(i).Tag.Get("json")+`": `+reference(v.Field(i), indent+"  "))
		}
		return list("{", "}", fields)
	case reflect.Slice:
		var elements []string
		for i := range v.Len() {
			elements = append(elements, reference(v.Index(i), indent+"  "))
		}
		return list("[", "]", elements)
	case reflect.String:
		return quote(v.String())
	case reflect.Bool, reflect.Int:
		return fmt.Sprint(v.Interface())
	}
	panic("unexpected type " + v.Type().String())
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteString(`\` + string(c))
		case strings.IndexByte("\b\t\n\f\r", c) >= 0:
			b.WriteString(`\` + string("btnfr"[strings.IndexByte("\b\t\n\f\r", c)]))
		case c < 0x20:
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func referenceReport(result model.AnalysisResult) string {
	return reference(reflect.ValueOf(result), "") + "\n"
}

// fill sets all fields below v. The functions decide the length of each list
// (-1 for nil), whether an optional value exists, and the text of each string.
func fill(v reflect.Value, length func() int, exists func() bool, text func() string) {
	switch v.Kind() {
	case reflect.Pointer:
		if exists() {
			v.Set(reflect.New(v.Type().Elem()))
			fill(v.Elem(), length, exists, text)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i), length, exists, text)
		}
	case reflect.Slice:
		if n := length(); n >= 0 {
			v.Set(reflect.MakeSlice(v.Type(), n, n))
			for i := range n {
				fill(v.Index(i), length, exists, text)
			}
		}
	case reflect.String:
		v.SetString(text())
	case reflect.Bool:
		v.SetBool(exists())
	case reflect.Int:
		v.SetInt(int64(length()))
	}
}

// complete returns a report with one element in every list, all optional
// values, and texts from the function.
func complete(text func() string) model.AnalysisResult {
	var result model.AnalysisResult
	fill(reflect.ValueOf(&result).Elem(), func() int { return 1 }, func() bool { return true }, text)
	return result
}

// normalized returns a copy with empty lists instead of nil.
func normalized(result model.AnalysisResult) model.AnalysisResult {
	return deepCopy(result, false)
}

// deepCopy returns a copy that shares no memory with the original.
func deepCopy(result model.AnalysisResult, keepNil bool) model.AnalysisResult {
	var clone func(v reflect.Value) reflect.Value
	clone = func(v reflect.Value) reflect.Value {
		c := reflect.New(v.Type()).Elem()
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				c.Set(reflect.New(v.Type().Elem()))
				c.Elem().Set(clone(v.Elem()))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				c.Field(i).Set(clone(v.Field(i)))
			}
		case reflect.Slice:
			if v.IsNil() && keepNil {
				return c
			}
			c.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
			for i := range v.Len() {
				c.Index(i).Set(clone(v.Index(i)))
			}
		default:
			c.Set(v)
		}
		return c
	}
	return clone(reflect.ValueOf(result)).Interface().(model.AnalysisResult)
}

// isValid reports whether all texts of the report are valid UTF-8.
func isValid(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Pointer:
		return v.IsNil() || isValid(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if !isValid(v.Field(i)) {
				return false
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			if !isValid(v.Index(i)) {
				return false
			}
		}
	case reflect.String:
		return utf8.ValidString(v.String())
	}
	return true
}
