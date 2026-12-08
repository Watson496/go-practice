package mcp

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"go-practice/internal/api"
	"go-practice/internal/joseki"
)

func Test定石資料を実戦の手順で探して詳細を取得する(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"資料.json": `[{"path":"辞書.sgf","scope":"local"}]`,
		"辞書.sgf":  `(;FF[4]SZ[9]CA[UTF-8]GN[ハサミ];B[cc];W[dc](;AB[gg]PL[B]C[右下に黒がある];B[ec]LB[fc:A]C[右辺を重視])(;B[cd]C[隅を受ける]))`,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	backend, err := api.NewPersistentServer(t.TempDir(), mcpIntegrationAI{})
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.LoadJoseki(filepath.Join(dir, "資料.json")); err != nil {
		t.Fatal(err)
	}
	app := httptest.NewServer(backend.Handler())
	defer app.Close()
	call := func(name, args string, target any) {
		t.Helper()
		result := callToolThroughRun(t, app.URL, name, args)
		if err := json.Unmarshal([]byte(result), target); err != nil {
			t.Fatalf("%sの応答：%s (%v)", name, result, err)
		}
	}
	var imported struct {
		Game struct {
			ID            string
			CurrentNodeID string
		} `json:"game"`
	}
	call("import_sgf", `{"contents":"(;FF[4]SZ[9]AB[aa];B[cc];W[dc])"}`, &imported)
	pos := imported.Game.ID + ":" + imported.Game.CurrentNodeID
	var found joseki.SearchResult
	call("search_joseki", `{"contextId":"`+pos+`","fromNodeId":"root","stones":null,"region":null}`, &found)
	if len(found.Hits) == 0 || found.Hits[0].Source != "辞書.sgf" {
		t.Fatalf("手順の検索結果：%+v", found)
	}
	ref, err := json.Marshal(found.Hits[0].Reference)
	if err != nil {
		t.Fatal(err)
	}
	var detail joseki.Detail
	call("get_joseki", `{"reference":`+string(ref)+`,"compare":{"contextId":"`+pos+`","region":["A9"]}}`, &detail)
	if detail.Source != "辞書.sgf" || len(detail.ChildPositions) == 0 ||
		detail.ActualTurn == "" {
		t.Fatalf("資料の詳細：%+v", detail)
	}
	distribution := `{"version":1,"branches":[{"node":2,"candidates":[{"moves":["cd"],"share_bps":10000}]}]}`
	var validated struct{ Version int }
	call("validate_joseki_distribution", `{"file":0,"distribution":`+strconv.Quote(distribution)+`}`, &validated)
	if validated.Version != 1 {
		t.Fatalf("検証後の配分JSON：%+v", validated)
	}
}

func Test定石資料の詳細取得でHTTPの拒否をツールエラーとして返す(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{"資料.json": `[{"path":"資料.sgf"}]`, "資料.sgf": "(;SZ[9])"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	backend, err := api.NewPersistentServer(t.TempDir(), mcpIntegrationAI{})
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.LoadJoseki(filepath.Join(dir, "資料.json")); err != nil {
		t.Fatal(err)
	}
	app := httptest.NewServer(backend.Handler())
	defer app.Close()
	response := callToolResponseThroughRun(t, app.URL, "get_joseki", `{"reference":{"file":1,"node":0,"boardSize":9}}`)
	toolResponseText(t, response, true)
}

func Test定石検索の大きなオフセットは転送用のJSONでも値を保つ(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("64ビット整数のオフセットを検証します")
	}
	const offset = "9007199254740993"
	normalized, _, err := validateToolArguments("search_joseki", json.RawMessage(`{"text":"三々","offset":`+offset+`}`))
	if err != nil {
		t.Fatal(err)
	}
	var forwarded struct {
		Offset json.Number `json:"offset"`
	}
	if err := json.Unmarshal(normalized, &forwarded); err != nil || forwarded.Offset.String() != offset {
		t.Fatalf("転送する検索オフセット = %s、エラー = %v", forwarded.Offset, err)
	}
}

func Test定石ツールの引数は入れ子の重複項目を拒否する(t *testing.T) {
	input := json.RawMessage(`{"reference":{"file":0,"node":0,"node":1,"boardSize":9}}`)
	if _, _, err := validateToolArguments("get_joseki", input); err == nil {
		t.Fatal("重複項目のある引数を受け付けました")
	}
}
