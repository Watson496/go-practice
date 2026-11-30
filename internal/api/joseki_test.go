package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func Test定石資料の詳細取得は参照先と入力の誤りを区別する(t *testing.T) {
	for _, test := range []struct {
		name, body string
		status     int
	}{
		{"存在しない資料", `{"reference":{"file":1,"node":0,"boardSize":9}}`, http.StatusNotFound},
		{"資料参照を省略", `{}`, http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, contents := range map[string]string{"資料.json": `[{"path":"資料.sgf"}]`, "資料.sgf": "(;FF[4]SZ[9])"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			server, err := NewPersistentServer(t.TempDir(), fixedAnalyzer{})
			if err != nil {
				t.Fatal(err)
			}
			if err := server.LoadJoseki(filepath.Join(dir, "資料.json")); err != nil {
				t.Fatal(err)
			}
			handler := server.Handler()

			assertStatus(t, performJSON(t, handler, http.MethodPost, "/api/agent/joseki/detail", test.body), test.status)
		})
	}
}

func Test定石の手順検索で開始局面が見つからない場合は404を返す(t *testing.T) {
	handler := newTestServer(t, fixedAnalyzer{}).Handler()
	created := createGameForTest(t, handler, `{"boardSize":9,"aiLevel":31}`)
	var state gameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	response := performJSON(t, handler, http.MethodPost, "/api/agent/joseki/search",
		`{"contextId":"`+state.Game.ID+`:root","fromNodeId":"missing"}`)
	assertStatus(t, response, http.StatusNotFound)
}

func Test定石検索の中断を入力エラーと区別する(t *testing.T) {
	for _, test := range []struct {
		name    string
		context func() (context.Context, context.CancelFunc)
		status  int
	}{
		{"キャンセル", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, cancel
		}, clientClosedRequestStatus},
		{"期限超過", func() (context.Context, context.CancelFunc) {
			return context.WithDeadline(context.Background(), time.Unix(0, 0))
		}, http.StatusGatewayTimeout},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := newTestServer(t, fixedAnalyzer{}).Handler()
			ctx, cancel := test.context()
			defer cancel()
			request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/agent/joseki/search", strings.NewReader(`{"text":"三々"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			assertStatus(t, response, test.status)
		})
	}
}
