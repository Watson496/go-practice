package joseki

import (
	"os"
	"path/filepath"
	"testing"

	"go-practice/internal/game"
)

func Test同梱の局所定石は指定した周辺の配石も照合する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	position := game.Snapshot{
		BoardSize:     19,
		CurrentPlayer: "W",
		Stones:        map[string]string{"O17": "B", "Q16": "B", "D4": "B"},
	}
	moves := catalog.PlayMoves(position)
	if moves["S15"] != 1 || moves["R14"] != -1 {
		t.Fatalf("右辺の黒石がないときの定石評価 = %v", moves)
	}
	position.Stones["R10"] = "B"
	moves = catalog.PlayMoves(position)
	if moves["S15"] != 0 || moves["R14"] != 0 {
		t.Fatalf("右辺の黒石があるときの定石評価 = %v", moves)
	}
}

func Test着手を有効にした資料だけ照合する(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"on.sgf":  "(;GM[1]FF[4]SZ[7];B[dd](;W[cd])(;W[cc]BM[1]))",
		"off.sgf": "(;GM[1]FF[4]SZ[7];B[dd];W[cc])",
		"資料.json": `[{"path":"on.sgf","scope":"whole","play":true},{"path":"off.sgf","scope":"whole"}]`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := Load(filepath.Join(dir, "資料.json"))
	if err != nil || len(catalog.Errors) != 0 {
		t.Fatalf("資料の読み込み = %v、エラー = %v", catalog, err)
	}
	session, err := game.NewConfiguredSession("外部資料の照合", 7, 7.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Play("D4"); err != nil {
		t.Fatal(err)
	}
	moves := catalog.PlayMoves(session.Snapshot())
	if moves["C4"] != 1 || moves["C5"] != -1 || len(moves) != 8 {
		t.Fatalf("照合結果 = %v", moves)
	}
}

func Test同梱定石の基本形と分岐を照合する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		moves []string
		want  []string
	}{
		{"星への三々", []string{"Q16", "R17"}, []string{"Q17", "R16"}},
		{"三々のノビと二段バネ", []string{"Q16", "R17", "R16", "Q17", "P17", "P18"}, []string{"O17", "P16"}},
		{"三々の二線のハイ", []string{"D16", "C17", "D17", "C16", "C15", "B15", "C14", "B14", "C13"}, []string{"B13"}},
		{"星への小ゲイマガカリ", []string{"Q16", "O17"}, []string{"O16", "R14", "Q14", "M17"}},
		{"星の一間バサミへの三々", []string{"Q16", "O17", "M17"}, []string{"R17"}},
		{"小目への小ゲイマガカリ", []string{"R16", "P17"}, []string{"Q15", "Q14", "M16"}},
		{"小目の二間高バサミ", []string{"R16", "P17", "M16"}, []string{"P14", "O16"}},
		{"村正の妖刀への分岐", []string{"R16", "P16", "M16"}, []string{"P14", "R17", "R15"}},
		{"小目のツケヒキ", []string{"R16", "P16"}, []string{"P17"}},
		{"小目のツケヒキのツギ", []string{"R16", "P16", "P17", "O17", "Q17"}, []string{"O16", "N16"}},
		{"小ナダレ・大ナダレ", []string{"R16", "P16", "P17", "Q16", "Q17", "R15"}, []string{"R17", "O16", "O17"}},
		{"高目へのツケヒキとカケ", []string{"Q15", "Q17"}, []string{"R17", "O16"}},
		{"高目への三々から二段バネ", []string{"Q15", "R17", "P17", "R15", "R14"}, []string{"Q16"}},
		{"目外しへの三々", []string{"R15", "R17"}, []string{"P16"}},
		{"目外しから大斜ガケ", []string{"R15", "Q17"}, []string{"P16", "O16"}},
		{"三々への肩ツキ", []string{"R17", "Q16", "R16"}, []string{"Q15", "Q14"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			position, err := game.NewConfiguredSession(tc.name, 19, 7.5, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, move := range tc.moves {
				if _, err := position.Play(move); err != nil {
					t.Fatal(err)
				}
			}
			actual := catalog.PlayMoves(position.Snapshot())
			for _, move := range tc.want {
				if actual[move] != 1 {
					t.Errorf("%sが定石候補にない: %v", move, actual)
				}
			}
		})
	}
}

func Test星の二間高バサミは打たれた後の応手を照合する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	position, err := game.NewConfiguredSession("星の二間高バサミ", 19, 7.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range []string{"Q16", "O17"} {
		if _, err := position.Play(move); err != nil {
			t.Fatal(err)
		}
	}
	if actual := catalog.PlayMoves(position.Snapshot()); actual["L16"] != 0 {
		t.Fatalf("二間高バサミそのものが着手候補に含まれた: %v", actual)
	}
	if _, err := position.Play("L16"); err != nil {
		t.Fatal(err)
	}
	if actual := catalog.PlayMoves(position.Snapshot()); actual["R14"] != 1 || actual["R17"] != 1 {
		t.Fatalf("二間高バサミへの応手 = %v", actual)
	}
}

func Test標準設定で布石の続きを照合する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		size  int
		moves []string
		want  []string
	}{
		{19, []string{"Q16", "D16", "Q4", "D4"}, []string{"Q10"}},
		{19, []string{"Q16", "D16", "Q4", "D4", "Q10"}, []string{"O17", "O3", "D10", "K16", "K4"}},
		{19, []string{"Q16", "D16", "R4", "D4"}, []string{"R9", "Q9", "P3", "F3"}},
		{19, []string{"Q16", "D4", "R4", "D16", "F3", "C6"}, []string{"L3"}},
		{19, []string{"Q16", "D16", "Q3", "D4", "F3", "C6"}, []string{"K4"}},
		{19, []string{"Q16", "D4", "Q3", "D16", "R9"}, []string{"O17", "N4"}},
		{19, []string{"R16", "D17", "Q3", "P17", "C4", "R5"}, []string{"Q15"}},
		{13, []string{"K4", "D10"}, []string{"D4", "K10"}},
		{13, []string{"K4", "K10", "D10"}, []string{"D4"}},
		{13, []string{"K10", "D10", "L4", "C4"}, []string{"J3"}},
		{13, []string{"K10", "D4", "C10", "L11", "L10"}, []string{"K11"}},
		{7, nil, []string{"D4"}},
		{7, []string{"D4"}, []string{"C4", "D3", "D5", "E4"}},
		{5, nil, []string{"C3"}},
		{9, nil, []string{"G7"}},
		{9, []string{"E5", "E3"}, []string{"F7", "F3"}},
		{9, []string{"E5", "E3", "F7"}, []string{"C4"}},
		{9, []string{"E5", "E3", "E7"}, []string{"E8"}},
		{9, []string{"E5", "E3", "F3"}, []string{"E7", "F7", "F4"}},
		{9, []string{"E5", "E3", "F3", "F4", "E4", "G3", "F2"}, []string{"D3"}},
		{9, []string{"E5", "D3"}, []string{"C4"}},
		{9, []string{"E5", "D3", "C4"}, []string{"F3"}},
		{9, []string{"E5", "D3", "C4", "F3"}, []string{"F7"}},
		{9, []string{"E6", "E4"}, []string{"G5"}},
		{9, []string{"E6", "E4", "G5"}, []string{"C5", "G3"}},
		{9, []string{"E6", "E4", "G5", "G3"}, []string{"C3"}},
		{9, []string{"F6", "D4"}, []string{"C3"}},
		{9, []string{"G6", "C4"}, []string{"D4"}},
		{9, []string{"G5", "D5"}, []string{"C5"}},
		{9, []string{"D6", "F4", "E4", "E3"}, []string{"D3"}},
		{9, []string{"D6", "F4", "E4", "E3", "D3", "F3"}, []string{"F7"}},
	} {
		s, err := game.NewConfiguredSession("布石の照合", tc.size, 7.5, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, move := range tc.moves {
			if _, err := s.Play(move); err != nil {
				t.Fatal(err)
			}
		}
		got := catalog.PlayMoves(s.Snapshot())
		for _, move := range tc.want {
			if got[move] != 1 {
				t.Errorf("%d路 %v: %sが布石候補にない: %v", tc.size, tc.moves, move, got)
			}
		}
	}
}

func Test九路の初手天元に対する同梱候補(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	position, err := game.NewConfiguredSession("九路の天元", 9, 7.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := position.Play("E5"); err != nil {
		t.Fatal(err)
	}
	moves := catalog.PlayMoves(position.Snapshot())
	if moves["D6"] != -1 || moves["D5"] != -1 || moves["D3"] != 1 || moves["E3"] != 1 {
		t.Fatalf("天元への同梱候補 = %v", moves)
	}
	for _, corner := range []string{"C3", "C7", "G3", "G7"} {
		if moves[corner] != 1 {
			t.Errorf("天元への三々 %s が同梱候補にない: %v", corner, moves)
		}
	}
	if _, err := position.Play("F4"); err != nil {
		t.Fatal(err)
	}
	if moves := catalog.PlayMoves(position.Snapshot()); moves["F5"] != 1 || moves["E4"] != 1 {
		t.Fatalf("天元へのコスミに対する黒の応手 = %v", moves)
	}
}

func Test九路天元の代表的な布石に白の応手が照合される(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		path    []string
		replies []string
	}{
		{"振り子", []string{"D7", "C6"}, []string{"E3", "C7", "F7", "G7", "F6", "C4"}},
		{"正三角形もどき2", []string{"D7", "F7"}, []string{"E3", "C5", "C6"}},
		{"サイドステップ", []string{"E3", "G5"}, []string{"D7", "E7", "G3"}},
		{"サイドステップの回転形", []string{"C5", "E7"}, []string{"G4", "G5", "C7"}},
		{"バックステップ", []string{"E7", "E3"}, []string{"E2", "C6", "G6", "C7", "G7"}},
		{"バックステップの白ケイマへの応手", []string{"E3", "E7", "G4"}, []string{"C4", "D3", "G5"}},
		{"リフティング", []string{"G5", "C4"}, []string{"F3", "F7", "C5", "D5", "D7"}},
		{"リフティングの狭い側にケイマ", []string{"E7", "D3", "C6", "G6", "G3"}, []string{"D7"}},
		{"リフティングの広い側にケイマ", []string{"G5", "C4", "F7", "F6"}, []string{"G6"}},
		{"風車で黒が取りに来たときの捨て石", []string{"E3", "D3", "D4", "E4", "C3", "D2", "F3", "C4", "D5", "B3"}, []string{"C5"}},
		{"三々に辺から迫る形", []string{"G3", "E3"}, []string{"G5", "G6"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			position, err := game.NewConfiguredSession(tc.name, 9, 7.5, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, move := range append([]string{"E5"}, tc.path...) {
				if _, err := position.Play(move); err != nil {
					t.Fatal(err)
				}
			}
			moves := catalog.PlayMoves(position.Snapshot())
			if len(moves) != len(tc.replies) {
				t.Errorf("同梱候補 = %v、期待値 = %v", moves, tc.replies)
			}
			for _, move := range tc.replies {
				if moves[move] != 1 {
					t.Errorf("%s が同梱候補にありません: %v", move, moves)
				}
			}
		})
	}
}

func Test九路の代表的な布石の続きを照合する(t *testing.T) {
	catalog, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name  string
		moves []string
	}{
		{"四三々", []string{"G7", "C3", "G3", "C7"}},
		{"小目と星からの二間ジマリ", []string{"G6", "D4", "D6", "F4"}},
		{"高目からのホワイトスライス", []string{"F5", "D5", "D4", "C4", "D3", "C3"}},
		{"高目からのブーツ", []string{"F5", "C5", "D5", "C6", "C4", "B4"}},
		{"星からのフラワー", []string{"F6", "D4", "E4", "E3", "D5", "C5", "E5", "C6"}},
		{"星からの馬の顔と飛行船", []string{"F6", "E3", "D6", "E8"}},
		{"星からの月食のオサエ", []string{"F6", "D4", "C3", "C4", "D3", "E3"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			position, err := game.NewConfiguredSession(scenario.name, 9, 7.5, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, move := range scenario.moves {
				if catalog.PlayMoves(position.Snapshot())[move] != 1 {
					t.Fatalf("手順 %v の着手 %s が同梱候補にない", scenario.moves, move)
				}
				if _, err := position.Play(move); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
