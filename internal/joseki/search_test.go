package joseki

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go-practice/internal/apicontract"
	"go-practice/internal/game"
)

func Test定石資料を検索条件に応じて照合する(t *testing.T) {
	for _, test := range []struct {
		name   string
		query  Search
		want   func(Hit) bool
		reject func(Hit) bool
	}{
		{"範囲外の着手を挟む手順", Search{BoardSize: 9, Region: []string{"C7:F7", "C6"}, Moves: []game.Move{
			{Color: "B", Coordinate: "C7"}, {Color: "W", Coordinate: "A9"},
			{Color: "B", Coordinate: "A1"}, {Color: "W", Coordinate: "D7"},
		}}, func(hit Hit) bool {
			return slices.Equal(hit.MatchedMoveIndices, []int{0, 3}) && slices.Equal(hit.InterveningMoveIndices, []int{1, 2})
		}, nil},
		{"盤サイズと黒白を変えた局所盤面", Search{BoardSize: 13, Stones: map[string]string{"C11": "W", "D11": "B", "A1": "B"}, Turn: "W", Region: []string{"C11:E11"}}, func(hit Hit) bool {
			return hit.SourceBoardSize == 9 && hit.Reference == (Reference{Node: 2, BoardSize: 13, SwapColors: true})
		}, func(hit Hit) bool {
			return hit.Reference.Node == 0
		}},
		{"表記を正規化した語句", Search{Text: "ハサミの掛かり"}, func(hit Hit) bool {
			return hit.Preview == "ハサミのカカリ"
		}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadTestCatalog(t, false)
			result, err := catalog.Search(context.Background(), test.query)
			if err != nil || !slices.ContainsFunc(result.Hits, test.want) ||
				test.reject != nil && slices.ContainsFunc(result.Hits, test.reject) {
				t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
			}
		})
	}
}

func Test定石資料の詳細取得は指定範囲の配置差を返す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	ref := Reference{BoardSize: 9, Node: 3}
	detail, err := catalog.Detail(ref, &BoardComparison{BoardSize: 9, Turn: "B", Region: []string{"G3"}}, 0)
	if err != nil || !slices.Equal(detail.Differences, []Difference{{Coordinate: "G3", Source: "B"}}) {
		t.Fatalf("配置差 = %+v、エラー = %v", detail.Differences, err)
	}
}

func Test定石資料の詳細取得は変換後の目印を返す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	ref := Reference{BoardSize: 9, Node: 3, Symmetry: 1}
	detail, err := catalog.Detail(ref, nil, 0)
	if err != nil || len(detail.ChildPositions) != 1 {
		t.Fatalf("資料の詳細 = %+v、エラー = %v", detail, err)
	}
	marks := detail.ChildPositions[0].Marks
	if !maps.Equal(marks["TR"], map[string]string{"H9": "TR", "J9": "TR", "H8": "TR", "J8": "TR"}) ||
		!maps.Equal(marks["SQ"], map[string]string{"G7": "SQ"}) || detail.ChildPositions[0].Labels["D7"] != "A" {
		t.Fatalf("変換後の目印 = %v、ラベル = %v", marks, detail.ChildPositions[0].Labels)
	}
}

func Test定石資料の詳細取得は子局面の解説を返す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	detail, err := catalog.Detail(Reference{BoardSize: 9, Node: 3}, nil, 0)
	if err != nil || len(detail.ChildPositions) != 1 || detail.ChildPositions[0].Comment != "右辺を重視" {
		t.Fatalf("資料の詳細 = %+v、エラー = %v", detail, err)
	}
}

func Test壊れた資料が混在しても検索でき読み込みエラーを返す(t *testing.T) {
	catalog := loadTestCatalog(t, true)
	result, err := catalog.Search(context.Background(), Search{Text: "右下に黒がある"})
	if err != nil || len(result.Hits) != 1 || len(result.LoadErrors) != 1 || filepath.Base(result.LoadErrors[0].Path) != "壊れた.sgf" {
		t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
	}
}

func loadTestCatalog(t *testing.T, broken bool) *Catalog {
	t.Helper()
	files := map[string]string{
		"資料.json": `[{"path":".","scope":"local"}]`,
		"辞書.sgf":  `(;FF[4]SZ[9]CA[UTF-8]GN[ハサミ];B[cc];W[dc]C[ハサミのカカリ](;AB[gg]PL[B]C[右下に黒がある];B[ec]LB[fc:A]TR[aa:bb][dd\:ee]SQ[cc]C[右辺を重視])(;B[cd]C[隅を受ける]))`,
	}
	if broken {
		files["壊れた.sgf"] = "(;FF[4]"
	}
	return loadCatalogFiles(t, files)
}

func loadCatalogFiles(t *testing.T, files map[string]string) *Catalog {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := Load(filepath.Join(dir, "資料.json"))
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func Test定石資料の着手列検索の上限(t *testing.T) {
	limit := apicontract.MaximumJosekiSequenceSize
	moves := slices.Repeat([]game.Move{{Color: "B", Coordinate: "C7"}, {Color: "W", Coordinate: "D7"}}, limit/2+1)
	for _, test := range []struct {
		name      string
		count     int
		wantError error
	}{
		{"上限ちょうど", limit, nil},
		{"上限を1手超える", limit + 1, errTooManySearchMoves},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadTestCatalog(t, false)
			_, err := catalog.Search(context.Background(), Search{BoardSize: 9, Moves: moves[:test.count]})
			if !errors.Is(err, test.wantError) {
				t.Fatalf("%d手の検索エラー = %v", test.count, err)
			}
		})
	}
}

func Test定石資料の実戦局面と検索条件の組み合わせ(t *testing.T) {
	for _, test := range []struct {
		name                  string
		query                 Search
		contextID, fromNodeID string
		wantError             error
	}{
		{name: "実戦の着手区間", query: Search{Region: []string{"D4"}, Offset: 20}, contextID: "game:n2", fromNodeID: "root"},
		{name: "開始局面だけ", fromNodeID: "root", wantError: errMissingSearchContext},
		{name: "語句と実戦局面", query: Search{Text: "ハサミ"}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "盤サイズと実戦局面", query: Search{BoardSize: 9}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "石の配置と実戦局面", query: Search{Stones: map[string]string{"D4": "B"}}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "手番と実戦局面", query: Search{Turn: "W"}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "仮の着手列と実戦局面", query: Search{Moves: []game.Move{{Color: "B", Coordinate: "D4"}}}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "空の石の配置と実戦局面", query: Search{Stones: map[string]string{}}, contextID: "game:n2", wantError: errSearchContextConflict},
		{name: "空の着手列と実戦局面", query: Search{Moves: []game.Move{}}, contextID: "game:n2", wantError: errSearchContextConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.query.ValidateContext(test.contextID, test.fromNodeID)
			if !errors.Is(err, test.wantError) {
				t.Fatalf("検索条件のエラー = %v", err)
			}
		})
	}
}

func Test定石検索は同じ盤面と後続変化をまとめる(t *testing.T) {
	catalog := loadCatalogFiles(t, map[string]string{
		"資料.json": `[{"path":"第一.sgf"},{"path":"第二.sgf"},{"path":"第三.sgf"}]`,
		"第一.sgf":  "(;FF[4]SZ[9]AB[bc]AW[de]PL[B];B[fg];W[cd])",
		"第二.sgf":  "(;FF[4]SZ[9]AB[bc]AW[de]PL[B];B[fg];W[cd])",
		"第三.sgf":  "(;FF[4]SZ[9]AB[bc]AW[de]PL[B];B[fg];W[ce])",
	})
	result, err := catalog.Search(context.Background(), Search{
		BoardSize: 9, Turn: "B", Stones: map[string]string{"B7": "B", "D5": "W"},
	})
	if err != nil || len(result.Hits) != 2 {
		t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
	}
	first, different := result.Hits[0], result.Hits[1]
	if first.Reference.File != 0 || len(first.OtherSources) != 1 || first.OtherSources[0].Reference.File != 1 ||
		different.Reference.File != 2 || len(different.OtherSources) != 0 {
		t.Fatalf("集約後の検索結果 = %+v", result.Hits)
	}
}

func Test定石資料の詳細取得は存在しない参照を拒否する(t *testing.T) {
	for _, test := range []struct {
		name string
		ref  Reference
	}{
		{"存在しない資料", Reference{File: 1, BoardSize: 9}},
		{"資料内に存在しない局面", Reference{Node: 100, BoardSize: 9}},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadTestCatalog(t, false)
			_, err := catalog.Detail(test.ref, nil, 0)
			if !errors.Is(err, ErrReferenceNotFound) {
				t.Fatalf("参照先が見つからない場合のエラー = %v", err)
			}
		})
	}
}

func Test定石資料の詳細取得の対称変換の上限(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	ref := Reference{BoardSize: 9, Symmetry: boardSymmetryCount - 1}
	if _, err := catalog.Detail(ref, nil, 0); err != nil {
		t.Fatalf("最後の対称変換のエラー = %v", err)
	}
	ref.Symmetry++
	if _, err := catalog.Detail(ref, nil, 0); !errors.Is(err, errInvalidSymmetry) {
		t.Fatalf("対称変換の範囲外のエラー = %v", err)
	}
}

func Test定石検索は空の語句と盤面と着手列を区別する(t *testing.T) {
	for _, test := range []struct {
		name      string
		query     Search
		wantError error
	}{
		{"空の盤面", Search{BoardSize: 9, Turn: "B", Stones: map[string]string{}}, nil},
		{"空の着手列", Search{BoardSize: 9, Moves: []game.Move{}}, errEmptySearchMoves},
		{"盤面と空の着手列", Search{BoardSize: 9, Turn: "B", Moves: []game.Move{}}, errSearchMovesWithBoard},
		{"空白だけの語句", Search{Text: "　 "}, errEmptyTextSearch},
		{"語句と空の配置", Search{Text: "ハサミ", Stones: map[string]string{}}, errInvalidTextSearch},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadTestCatalog(t, false)
			_, err := catalog.Search(context.Background(), test.query)
			if !errors.Is(err, test.wantError) {
				t.Fatalf("検索エラー = %v", err)
			}
		})
	}
}

func Test定石検索のページ境界(t *testing.T) {
	for _, test := range []struct {
		name              string
		count, nextOffset int
	}{
		{"上限ちょうど", searchPageSize, 0},
		{"上限を1件超える", searchPageSize + 1, searchPageSize},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf"}]`,
				"資料.sgf":  strings.Repeat("(;SZ[9]C[ハサミ])", test.count),
			})
			query := Search{Text: "ハサミ"}
			first, err := catalog.Search(context.Background(), query)
			if err != nil || len(first.Hits) != searchPageSize || first.NextOffset != test.nextOffset {
				t.Fatalf("最初のページの件数 = %d、次の開始位置 = %d、エラー = %v", len(first.Hits), first.NextOffset, err)
			}
			if test.nextOffset == 0 {
				return
			}
			query.Offset = first.NextOffset
			last, err := catalog.Search(context.Background(), query)
			if err != nil || len(last.Hits) != 1 || last.NextOffset != 0 {
				t.Fatalf("次のページの件数 = %d、次の開始位置 = %d、エラー = %v", len(last.Hits), last.NextOffset, err)
			}
			if last.Hits[0].Reference.Node != searchPageSize {
				t.Fatalf("残り1件の局面番号 = %d", last.Hits[0].Reference.Node)
			}
		})
	}
}

func Test定石検索は後続手を上限まで返す(t *testing.T) {
	for _, test := range []struct {
		name     string
		children int
	}{
		{"上限ちょうど", searchNextMoveLimit},
		{"上限を1手超える", searchNextMoveLimit + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var source strings.Builder
			source.WriteString("(;SZ[19]C[後続手の例]")
			for i := range test.children {
				source.WriteString("(;B[")
				source.WriteByte('a' + byte(i))
				source.WriteString("a])")
			}
			source.WriteByte(')')
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf"}]`,
				"資料.sgf":  source.String(),
			})
			result, err := catalog.Search(context.Background(), Search{Text: "後続手の例"})
			if err != nil || len(result.Hits) != 1 {
				t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
			}
			if got := len(result.Hits[0].Next); got != searchNextMoveLimit {
				t.Fatalf("後続手の件数 = %d、期待値 = %d", got, searchNextMoveLimit)
			}
		})
	}
}

func Test定石検索は解説プレビューを文字数の上限で切り詰める(t *testing.T) {
	want := strings.Repeat("定", searchPreviewRuneLimit-1) + "石"
	for _, test := range []struct {
		name, comment string
	}{
		{"上限ちょうど", want},
		{"上限を1文字超える", want + "集"},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf"}]`,
				"資料.sgf":  "(;SZ[9]C[" + test.comment + "])",
			})
			result, err := catalog.Search(context.Background(), Search{Text: "定石"})
			if err != nil || len(result.Hits) != 1 {
				t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
			}
			if got := result.Hits[0].Preview; got != want {
				t.Fatalf("解説プレビュー = %q、期待値 = %q", got, want)
			}
		})
	}
}

func Test定石資料の走査はキャンセル後に次の局面へ進まない(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var positions []catalogPosition
	var scanErr error
	for position, err := range catalog.positions(ctx) {
		if err != nil {
			scanErr = err
			break
		}
		positions = append(positions, position)
		cancel()
	}
	if !errors.Is(scanErr, context.Canceled) || !slices.Equal(positions, []catalogPosition{{file: 0, node: 0}}) {
		t.Fatalf("走査で取得した局面 = %v、エラー = %v", positions, scanErr)
	}
}

func Test定石の手順検索は入力列で最初に一致しなかった着手の位置を示す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	result, err := catalog.Search(context.Background(), Search{BoardSize: 9, Moves: []game.Move{
		{Color: "B", Coordinate: "C7"}, {Color: "W", Coordinate: "A9"},
	}})
	if err != nil || !slices.ContainsFunc(result.Hits, func(hit Hit) bool {
		return slices.Equal(hit.MatchedMoveIndices, []int{0}) && hit.FirstUnmatchedMoveIndex != nil && *hit.FirstUnmatchedMoveIndex == 1
	}) {
		t.Fatalf("手順検索の結果 = %+v、エラー = %v", result, err)
	}
}

func Test定石の手順検索は範囲外の着手で取った範囲内の石を示す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	result, err := catalog.Search(context.Background(), Search{BoardSize: 9, Region: []string{"C7:D7"}, Moves: []game.Move{
		{Color: "B", Coordinate: "C7"}, {Color: "W", Coordinate: "C8", Captured: []string{"C7", "C9"}},
	}})
	if err != nil || !slices.ContainsFunc(result.Hits, func(hit Hit) bool {
		return slices.Equal(hit.MatchedMoveIndices, []int{0}) && slices.Equal(hit.InterveningCaptures[1], []string{"C7"})
	}) {
		t.Fatalf("手順検索の結果 = %+v、エラー = %v", result, err)
	}
}

func Test定石の手順検索は終了局面だけが一致した候補を返す(t *testing.T) {
	catalog := loadTestCatalog(t, false)
	result, err := catalog.Search(context.Background(), Search{
		BoardSize: 9, Region: []string{"C7:D7"},
		Moves:     []game.Move{{Color: "B", Coordinate: "D7"}},
		EndStones: map[string]string{"C7": "B", "D7": "W", "A9": "B"}, EndTurn: "B",
	})
	if err != nil || !slices.ContainsFunc(result.Hits, func(hit Hit) bool {
		return hit.Reference == (Reference{Node: 2, BoardSize: 9}) &&
			len(hit.MatchedMoveIndices) == 0 && hit.FinalPositionMatchesInComparedRegion
	}) || slices.ContainsFunc(result.Hits, func(hit Hit) bool {
		return hit.Reference.Node == 0 && hit.FinalPositionMatchesInComparedRegion
	}) {
		t.Fatalf("手順検索の結果 = %+v、エラー = %v", result, err)
	}
}

func Test定石の語句検索は別々の項目をまたいで一致しない(t *testing.T) {
	catalog := loadCatalogFiles(t, map[string]string{
		"資料.json": `[{"path":"資料.sgf"}]`,
		"資料.sgf":  "(;SZ[9]GN[ハサミ]N[カカリ]GC[定石]C[布石])",
	})
	for _, term := range []string{"ミ資料", "sgfカカリ", "石布"} {
		result, err := catalog.Search(context.Background(), Search{Text: term})
		if err != nil || len(result.Hits) != 0 {
			t.Errorf("語句 %q の検索結果 = %+v、エラー = %v", term, result, err)
		}
	}
}

func Test定石検索は同じ出典の同等な対称変換を別出典に数えない(t *testing.T) {
	catalog := loadCatalogFiles(t, map[string]string{
		"資料.json": `[{"path":"第一.sgf"},{"path":"第二.sgf"}]`,
		"第一.sgf":  "(;SZ[9])",
		"第二.sgf":  "(;SZ[9])",
	})
	result, err := catalog.Search(context.Background(), Search{BoardSize: 9, Turn: "B"})
	if err != nil || len(result.Hits) != 1 {
		t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
	}
	hit := result.Hits[0]
	if len(hit.OtherSources) != 1 || hit.OtherSources[0].Reference.File == hit.Reference.File {
		t.Fatalf("別出典 = %+v", hit.OtherSources)
	}
}

func Test定石検索は全盤資料と棋譜別の局所指定を区別する(t *testing.T) {
	for _, test := range []struct {
		name  string
		query Search
		node  int
		scope string
	}{
		{"全盤検索には全盤資料が一致する", Search{BoardSize: 9, Turn: "B", Stones: map[string]string{"A9": "B"}}, 0, "whole"},
		{"局所検索には棋譜別に局所を指定した資料だけが一致する", Search{BoardSize: 9, Turn: "B", Region: []string{"E5"}}, 1, "local"},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf","scope":"whole","games":{"2":"local"}}]`,
				"資料.sgf":  "(;SZ[9]AB[aa])(;SZ[9]AB[ba])",
			})
			result, err := catalog.Search(context.Background(), test.query)
			if err != nil || len(result.Hits) == 0 {
				t.Fatalf("検索結果 = %+v、エラー = %v", result, err)
			}
			for _, hit := range result.Hits {
				if hit.Reference.Node != test.node || hit.Scope != test.scope || len(hit.OtherSources) != 0 {
					t.Fatalf("検索結果に対象外の資料が含まれています：%+v", hit)
				}
			}
		})
	}
}
