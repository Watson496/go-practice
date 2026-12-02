package apicontract

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func Test必須JSON項目はタグに記載した項目名を返す(t *testing.T) {
	type input struct {
		Required int `json:"requiredValue,omitempty" required:"true"`
		Optional int `json:"optionalValue"`
		Ignored  int `json:"-" required:"true"`
		Untagged int `required:"true"`
	}
	got := RequiredJSONFields(reflect.TypeFor[input]())
	want := []string{"requiredValue"}
	if !slices.Equal(got, want) {
		t.Fatalf("必須JSON項目 = %v、期待値 = %v", got, want)
	}
}

func Test定石資料の詳細入力で不正なJSON項目を拒否する(t *testing.T) {
	for _, test := range []struct {
		name, body string
	}{
		{"数値の資料参照", `{"reference":1}`},
		{"配置にnullの石を指定", `{"reference":{"file":0,"node":0,"boardSize":9},"compare":{"boardSize":9,"turn":"B","stones":{"C7":null}}}`},
		{"比較範囲にnullの要素を指定", `{"reference":{"file":0,"node":0,"boardSize":9},"compare":{"contextId":"game:root","region":[null]}}`},
		{"資料番号を省略", `{"reference":{"node":0,"boardSize":9}}`},
		{"比較にnullを指定", `{"reference":{"file":0,"node":0,"boardSize":9},"compare":null}`},
		{"比較に検索用のオフセットを指定", `{"reference":{"file":0,"node":0,"boardSize":9},"compare":{"boardSize":9,"turn":"B","offset":1}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateJSONShape(json.RawMessage(test.body), reflect.TypeFor[JosekiDetailRequest]()); err == nil {
				t.Fatalf("詳細取得の入力エラー = %v", err)
			}
		})
	}
}

func Test定石検索の入力でオブジェクト要素の型を検証する(t *testing.T) {
	for _, test := range []struct {
		name, body string
	}{
		{"数値の着手要素", `{"moves":[1]}`},
		{"数値の配置色", `{"stones":{"C7":3}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateJSONShape(json.RawMessage(test.body), reflect.TypeFor[JosekiSearchRequest]()); err == nil {
				t.Fatal("不正な検索入力を受け付けました")
			}
		})
	}
}

func Test既存JSONの配列とマップでnullの要素を受け付ける(t *testing.T) {
	type input struct {
		Captures map[string]int `json:"captures"`
		Moves    []string       `json:"moves"`
	}
	raw := json.RawMessage(`{"captures":{"B":null,"W":0},"moves":[null]}`)
	if err := ValidateJSONShape(raw, reflect.TypeFor[*input]()); err != nil {
		t.Fatalf("従来のJSON入力の検証エラー = %v", err)
	}
}
