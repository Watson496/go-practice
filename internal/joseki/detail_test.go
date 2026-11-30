package joseki

import (
	"strings"
	"testing"
)

func Test定石資料の詳細取得は直前の局面を上限まで返す(t *testing.T) {
	for _, test := range []struct {
		name      string
		ancestors int
		firstNode int
	}{
		{"上限ちょうど", detailPositionLimit, 0},
		{"上限を1局面超える", detailPositionLimit + 1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf"}]`,
				"資料.sgf":  "(;SZ[9]" + strings.Repeat(";C[解説]", test.ancestors) + ")",
			})
			detail, err := catalog.Detail(Reference{BoardSize: 9, Node: test.ancestors}, nil, 0)
			if err != nil || len(detail.Before) != detailPositionLimit {
				t.Fatalf("直前の局面数 = %d、エラー = %v", len(detail.Before), err)
			}
			for i, diagram := range detail.Before {
				if diagram.Node != test.firstNode+i {
					t.Fatalf("直前の局面の番号 = %d、期待値 = %d", diagram.Node, test.firstNode+i)
				}
			}
		})
	}
}

func Test定石資料の詳細取得は指定位置から子局面を上限まで返す(t *testing.T) {
	for _, test := range []struct {
		name                        string
		children, offset, wantCount int
	}{
		{"上限ちょうど", detailPositionLimit, 0, detailPositionLimit},
		{"上限を1局面超える", detailPositionLimit + 1, 0, detailPositionLimit},
		{"次のページ", detailPositionLimit + 1, detailPositionLimit, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := loadCatalogFiles(t, map[string]string{
				"資料.json": `[{"path":"資料.sgf"}]`,
				"資料.sgf":  "(;SZ[9]" + strings.Repeat("(;C[変化])", test.children) + ")",
			})
			detail, err := catalog.Detail(Reference{BoardSize: 9}, nil, test.offset)
			if err != nil || len(detail.ChildPositions) != test.wantCount {
				t.Fatalf("子局面数 = %d、エラー = %v", len(detail.ChildPositions), err)
			}
			for i, diagram := range detail.ChildPositions {
				if want := test.offset + i + 1; diagram.Node != want {
					t.Fatalf("子局面の番号 = %d、期待値 = %d", diagram.Node, want)
				}
			}
		})
	}
}
