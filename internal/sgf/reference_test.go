package sgf

import (
	"errors"
	"strings"
	"testing"
)

func Test資料SGFの読み込み上限(t *testing.T) {
	record := "(;SZ[9])"
	for _, test := range []struct {
		name               string
		atLimit, overLimit string
		nodes              int
		kind               inputLimitKind
	}{
		{"ファイルサイズ", record + strings.Repeat(" ", MaximumReferenceBytes-len(record)), record + strings.Repeat(" ", MaximumReferenceBytes-len(record)+1), 1, inputByteLimit},
		{"棋譜集合の局面数", strings.Repeat(record, maximumReferenceNodes), strings.Repeat(record, maximumReferenceNodes+1), maximumReferenceNodes, inputNodeLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, err := DecodeReference([]byte(test.atLimit))
			if err != nil || len(nodes) != test.nodes {
				t.Fatalf("上限ちょうどの結果 = %d局面、エラー = %v", len(nodes), err)
			}
			var limit *inputSizeLimitError
			if _, err := DecodeReference([]byte(test.overLimit)); !errors.As(err, &limit) || limit.kind != test.kind {
				t.Fatalf("上限超過のエラー = %v", err)
			}
		})
	}
}

func Test資料SGFは囲碁の棋譜集合だけを読む(t *testing.T) {
	if nodes, err := DecodeReference([]byte("(;SZ[9])(;GM[1]SZ[13])")); err != nil || len(nodes) != 2 {
		t.Fatalf("棋譜集合 = %v、エラー = %v", nodes, err)
	}
	var decoded *decodeError
	if _, err := DecodeReference([]byte("(;GM[1])(;GM[2])")); !errors.As(err, &decoded) || decoded.reason != reasonGameType {
		t.Fatalf("囲碁以外を含む棋譜集合のエラー = %v", err)
	}
}

func Test資料SGFの読み込みの拒否理由(t *testing.T) {
	for _, test := range []struct {
		name, source string
		reason       decodeErrorReason
	}{
		{"不正なUTF-8", "(;CA[UTF-8]C[\xff])", reasonEncoding},
		{"UTF-8以外のCAと非ASCII文字", "(;CA[Shift_JIS]C[布石])", reasonCharset},
		{"閉じ括弧がない", "(;SZ[9]", reasonSyntax},
		{"非対応の盤サイズ", "(;SZ[8])", reasonBoardSize},
		{"正方形でない盤", "(;SZ[9:7])", reasonBoardSize},
		{"手番プロパティの重複", "(;SZ[9]PL[B]PL[W])", reasonProperty},
		{"途中の局面の不正な手番", "(;SZ[9];PL[X])", reasonSetup},
		{"エスケープされた初期配置の区切り", `(;SZ[9]AB[aa\:bb])`, reasonSetup},
		{"黒白の配置が同じ交点", "(;SZ[9]AB[cc]AW[cc])", reasonSetup},
		{"空点と配置が同じ交点", "(;SZ[9]AE[cc]AB[cc])", reasonSetup},
		{"盤外の初期配置", "(;SZ[9]AB[jj])", reasonSetup},
		{"複数の着手座標", "(;SZ[9];B[aa][bb])", reasonMove},
		{"着手プロパティの重複", "(;SZ[9];B[aa]B[bb])", reasonProperty},
		{"盤外の着手", "(;SZ[9];B[jj])", reasonMove},
		{"同じ局面に黒と白の着手", "(;SZ[9];B[aa]W[bb])", reasonMove},
	} {
		t.Run(test.name, func(t *testing.T) {
			var decoded *decodeError
			if _, err := DecodeReference([]byte(test.source)); !errors.As(err, &decoded) || decoded.reason != test.reason {
				t.Fatalf("資料SGFの読み込みエラー = %v", err)
			}
		})
	}
}

func Test資料SGFの初期手番(t *testing.T) {
	for _, test := range []struct {
		name, source, turn string
	}{
		{"白から始まる手順", "(;FF[4]SZ[9];W[cc])", "W"},
		{"手順より明示した手番を優先", "(;FF[4]SZ[9]PL[B];W[cc])", "B"},
		{"着手のない置き碁", "(;FF[4]SZ[9]HA[2]AB[cc][gg])", "W"},
		{"手番も着手もない局面", "(;FF[4]SZ[9])", "B"},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, err := DecodeReference([]byte(test.source))
			if err != nil || len(nodes) == 0 || nodes[0].Turn != test.turn {
				t.Fatalf("初期手番の読み込み結果 = %v、エラー = %v", nodes, err)
			}
		})
	}
}

func Test資料SGFの着手で呼吸点のない連を盤から除く(t *testing.T) {
	for _, test := range []struct {
		name, source string
		stones       map[int]byte
	}{
		{"相手の石を取る", "(;SZ[9]AB[ba]AW[aa];B[ab])", map[int]byte{1: 'B', 9: 'B'}},
		{"着手でつないだ自分の連が取られる", "(;SZ[9]AB[aa]AW[ba][bb][ac];B[ab])", map[int]byte{1: 'W', 10: 'W', 18: 'W'}},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, err := DecodeReference([]byte(test.source))
			if err != nil || len(nodes) != 2 {
				t.Fatalf("資料の局面数 = %d、エラー = %v", len(nodes), err)
			}
			want := make([]byte, 9*9)
			for point, color := range test.stones {
				want[point] = color
			}
			if nodes[1].Board != string(want) {
				t.Fatalf("着手後の盤面 = %q、期待値 = %q", nodes[1].Board, want)
			}
		})
	}
}

func Test資料SGFの別の分岐の着手は盤面に混ざらない(t *testing.T) {
	nodes, err := DecodeReference([]byte("(;SZ[9](;B[aa])(;B[bb]))"))
	if err != nil || len(nodes) != 3 {
		t.Fatalf("資料の局面数 = %d、エラー = %v", len(nodes), err)
	}
	if nodes[1].Board[0] != 'B' || nodes[1].Board[10] != 0 ||
		nodes[2].Board[0] != 0 || nodes[2].Board[10] != 'B' {
		t.Fatalf("分岐ごとの盤面 = %q、%q", nodes[1].Board, nodes[2].Board)
	}
}
