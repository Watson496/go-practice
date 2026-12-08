package mcp

import (
	"fmt"
	"reflect"
	"slices"

	"go-practice/internal/apicontract"
)

func josekiRequestType(name string) reflect.Type {
	switch name {
	case "search_joseki":
		return reflect.TypeFor[apicontract.JosekiSearchRequest]()
	case "get_joseki":
		return reflect.TypeFor[apicontract.JosekiDetailRequest]()
	default:
		return nil
	}
}

func josekiTools() []map[string]any {
	search := josekiInputSchema(josekiRequestType("search_joseki"))
	detail := josekiInputSchema(josekiRequestType("get_joseki"))
	return []map[string]any{
		toolWithInputSchema("validate_joseki_distribution", "定石候補の配分JSONを検証", "get_josekiで調べた外部SGFの分岐に対して配分JSONを作り、このツールで検証する。versionは1、branchesの各要素はprefix（SGF座標の着手列）またはnode（get_josekiの資料内局面番号）、必要に応じてgame（棋譜番号）、candidates（movesとshare_bpsの組）を指定する。share_bpsは局面ごとに合計10000。検証済みJSONを返す。", objectSchema(map[string]any{
			"file":         map[string]any{"type": "integer", "description": "get_josekiで指定する外部資料の番号。"},
			"distribution": map[string]any{"type": "string", "description": "検証する配分JSONの文字列。"},
		}, []string{"file", "distribution"}), true, false),
		toolWithInputSchema("search_joseki", "定石・布石資料を探す", "登録済みの外部SGFを盤面、着手列、語句のいずれかで探す。局所を調べるときはregionで比較する交点を指定する。結果のreferenceをget_josekiに渡す。", search, true, false),
		toolWithInputSchema("get_joseki", "定石・布石資料の変化と解説を取得", "資料の前後の手順・分岐・解説・出典を取得する。compareで実戦や仮の盤面との差を確認できる。子局面を開くにはreferenceのnodeを返された子局面番号に変更する。", detail, true, false),
	}
}

var josekiFieldDescriptions = map[string]string{
	"Color":       "BまたはW。",
	"Coordinate":  "GTP座標またはpass。",
	"Captured":    "着手で取った石の座標が分かる場合に指定する。",
	"ContextID":   "過去の局面を含む対局ID:局面ID。",
	"BoardSize":   "仮の盤面または着手列の盤サイズ。",
	"Stones":      "GTP座標をキー、BまたはWを値とする仮の配置。",
	"Turn":        "仮の盤面の手番。BまたはW。",
	"Region":      "比較するGTP座標と矩形（例 O15:T19）。省略時は全盤。",
	"FromNodeID":  fmt.Sprintf("実戦手順の開始局面ID。contextIdは終了局面を指す。実戦区間は%d手以下。", apicontract.MaximumJosekiSequenceSize),
	"Moves":       "仮の着手列。",
	"Text":        "戦法名・図名・解説を検索する語句。",
	"Offset":      "前の結果のnextOffset。",
	"File":        "資料番号。",
	"Node":        "資料内の局面番号。",
	"Symmetry":    "検索結果の対称変換。",
	"XOffset":     "検索結果の横方向の移動量。",
	"YOffset":     "検索結果の縦方向の移動量。",
	"Reference":   "search_josekiが返した資料の識別情報。",
	"Compare":     "資料と比較する実戦局面または仮の盤面。",
	"ChildOffset": "子局面の取得を始める位置。",
}

func josekiInputSchema(input reflect.Type) map[string]any {
	if input.Kind() == reflect.Pointer {
		input = input.Elem()
	}
	switch input.Kind() {
	case reflect.String:
		return stringSchema()
	case reflect.Int:
		return map[string]any{"type": "integer"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": josekiInputSchema(input.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": josekiInputSchema(input.Elem())}
	case reflect.Struct:
		properties := make(map[string]any)
		for _, field := range reflect.VisibleFields(input) {
			name := apicontract.JSONFieldName(field)
			if name == "" {
				continue
			}
			property := josekiInputSchema(field.Type)
			if apicontract.JSONFieldAllowsNull(field) {
				property["type"] = []string{property["type"].(string), "null"}
			}
			if description := josekiFieldDescriptions[field.Name]; description != "" {
				property["description"] = description
			}
			switch {
			case input == reflect.TypeFor[apicontract.JosekiReference]() && field.Name == "BoardSize":
				property["description"] = "変換先の盤サイズ。"
			case input == reflect.TypeFor[apicontract.JosekiSearchRequest]() && field.Name == "Moves":
				property["maxItems"] = apicontract.MaximumJosekiSequenceSize
			}
			properties[name] = property
		}
		required := apicontract.RequiredJSONFields(input)
		slices.Sort(required)
		return objectSchema(properties, required)
	default:
		panic(fmt.Sprintf("定石ツールの入力型%vをスキーマに変換できません", input))
	}
}
