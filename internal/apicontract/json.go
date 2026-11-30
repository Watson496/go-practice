package apicontract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"go-practice/internal/game"
)

// JSONFieldName は明示的なJSON項目名を返す。対象外のフィールドでは空文字列を返す。
func JSONFieldName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "-" {
		return ""
	}
	return name
}

// RequiredJSONFields は構造体のJSON入力で必須となる項目名を返す。
func RequiredJSONFields(structType reflect.Type) []string {
	var names []string
	for _, field := range reflect.VisibleFields(structType) {
		name := JSONFieldName(field)
		if field.Tag.Get("required") == "true" && name != "" {
			names = append(names, name)
		}
	}
	return names
}

// JSONFieldAllowsNull はJSON項目が明示的なnullを受け付けるかを返す。
func JSONFieldAllowsNull(field reflect.StructField) bool {
	if field.Tag.Get("null") == "reject" {
		return false
	}
	return jsonTypeAllowsNull(field.Type)
}

// jsonTypeAllowsNull はJSON値の型がnullを受け付けるかを返す。
func jsonTypeAllowsNull(valueType reflect.Type) bool {
	switch valueType.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface:
		return true
	default:
		return false
	}
}

var errInvalidJSONValueType = errors.New("JSONの値の型が不正です")

// ValidateJSONShape は解析済みJSONの項目、型、必須指定を入力型に照らして検証する。
func ValidateJSONShape(raw json.RawMessage, targetType reflect.Type) error {
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	validator := jsonShapeValidator{}
	switch targetType {
	case reflect.TypeFor[JosekiSearchRequest](), reflect.TypeFor[JosekiDetailRequest]():
		validator.rejectNullCollectionElements = true
	}
	return validator.validateValue(raw, targetType, "")
}

type jsonShapeValidator struct {
	rejectNullCollectionElements bool
}

func jsonMemberPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}

func (validator jsonShapeValidator) validateMember(raw json.RawMessage, targetType reflect.Type, path string, nullable bool) error {
	if !nullable && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("JSONの項目%qにはnullを指定できません", path)
	}
	return validator.validateValue(raw, targetType, path)
}

func (validator jsonShapeValidator) validateValue(raw json.RawMessage, targetType reflect.Type, path string) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	if targetType == reflect.TypeOf(json.RawMessage(nil)) {
		return nil
	}
	switch targetType.Kind() {
	case reflect.Struct:
		if len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' {
			if path == "" {
				return errors.New("JSONの最上位にはオブジェクトを指定してください")
			}
			return fmt.Errorf("JSONの項目%qにはオブジェクトを指定してください", path)
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return errors.New("JSONの構文が不正です")
		}
		fields := make(map[string]reflect.StructField)
		for _, field := range reflect.VisibleFields(targetType) {
			if name := JSONFieldName(field); name != "" {
				fields[name] = field
			}
		}
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := object[key]
			fieldPath := jsonMemberPath(path, key)
			field, ok := fields[key]
			if !ok {
				return fmt.Errorf("JSONに不明な項目%qがあります", fieldPath)
			}
			if err := validator.validateMember(value, field.Type, fieldPath, JSONFieldAllowsNull(field)); err != nil {
				if errors.Is(err, errInvalidJSONValueType) {
					return fmt.Errorf("JSONの項目%qの値の型が不正です", fieldPath)
				}
				return err
			}
			if field.Tag.Get("value") == "komi" && !bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !game.IsValidKomiLiteral(string(value)) {
				return fmt.Errorf("JSONの項目%qのコミは%.0f以上%.0f以下の0.5目単位で指定してください", fieldPath, game.MinimumKomi, game.MaximumKomi)
			}
		}
		for _, name := range RequiredJSONFields(targetType) {
			if _, exists := object[name]; exists {
				continue
			}
			fieldPath := jsonMemberPath(path, name)
			return fmt.Errorf("JSONに必須の項目%qがありません", fieldPath)
		}
	case reflect.Slice, reflect.Array:
		var values []json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return fmt.Errorf("JSONの項目%qには配列を指定してください", path)
		}
		for index, value := range values {
			elementPath := fmt.Sprintf("%s[%d]", path, index)
			if err := validator.validateMember(value, targetType.Elem(), elementPath, !validator.rejectNullCollectionElements || jsonTypeAllowsNull(targetType.Elem())); err != nil {
				return err
			}
		}
	case reflect.Map:
		var values map[string]json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return fmt.Errorf("JSONの項目%qにはオブジェクトを指定してください", path)
		}
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			elementPath := jsonMemberPath(path, key)
			if err := validator.validateMember(values[key], targetType.Elem(), elementPath, !validator.rejectNullCollectionElements || jsonTypeAllowsNull(targetType.Elem())); err != nil {
				return err
			}
		}
	default:
		value := reflect.New(targetType).Interface()
		if err := json.Unmarshal(raw, value); err != nil {
			return errInvalidJSONValueType
		}
	}
	return nil
}
