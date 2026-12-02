package joseki

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test定石資料の設定ファイルの上限(t *testing.T) {
	atLimit := "[]" + strings.Repeat(" ", maximumConfigBytes-len("[]"))
	for _, test := range []struct {
		name     string
		contents string
		tooLarge bool
	}{
		{"上限ちょうど", atLimit, false},
		{"上限を1バイト超える", atLimit + "x", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "資料.json")
			if err := os.WriteFile(path, []byte(test.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			catalog, err := Load(path)
			if test.tooLarge {
				if catalog != nil || !errors.Is(err, errConfigTooLarge) {
					t.Fatalf("上限超過の読み込み結果 = %v、エラー = %v", catalog, err)
				}
			} else if catalog == nil || err != nil {
				t.Fatalf("上限ちょうどの読み込み結果 = %v、エラー = %v", catalog, err)
			}
		})
	}
}

func Test定石資料はディレクトリへのシンボリックリンクから読める(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "保管先")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("保管先", filepath.Join(dir, "辞書")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "資料.sgf"), []byte("(;SZ[9]C[三々])"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "資料.json")
	if err := os.WriteFile(config, []byte(`[{"path":"辞書"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	result, err := catalog.Search(context.Background(), Search{Text: "三々"})
	if err != nil || len(result.LoadErrors) != 0 || len(result.Hits) != 1 || result.Hits[0].Source != filepath.Join("辞書", "資料.sgf") {
		t.Fatalf("資料の検索結果 = %+v、エラー = %v", result, err)
	}
}

func Test定石資料の登録設定を理由別に拒否する(t *testing.T) {
	for _, test := range []struct {
		name, contents string
		want           error
	}{
		{"JSON配列以外", `{}`, errConfigFormat},
		{"複数のJSON値", `[] []`, errConfigFormat},
		{"パスの省略", `[{}]`, errConfigPath},
		{"資料の範囲が不正", `[{"path":"資料.sgf","scope":"invalid"}]`, errConfigScope},
		{"棋譜番号が範囲外", `[{"path":"資料.sgf","games":{"0":"local"}}]`, errConfigGame},
		{"棋譜ごとの範囲が不正", `[{"path":"資料.sgf","games":{"1":"invalid"}}]`, errConfigGameScope},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "資料.json")
			if err := os.WriteFile(path, []byte(test.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if catalog, err := Load(path); catalog != nil || !errors.Is(err, test.want) {
				t.Fatalf("設定の読み込み結果 = %v、エラー = %v", catalog, err)
			}
		})
	}
}
