package katago

import (
	"context"
	"math"
	"testing"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/joseki"
)

type rankedAnalysisStub func(RankedAnalysisRequest) RankedAnalysis

func (stub rankedAnalysisStub) AnalyzeRankedPosition(_ context.Context, _ game.Snapshot, request RankedAnalysisRequest) (RankedAnalysis, error) {
	return stub(request), nil
}

func Test着手の抽選に推定損失の補正を適用する(t *testing.T) {
	position := game.Snapshot{BoardSize: 5, CurrentPlayer: "B"}
	policy := make([]float64, 26)
	// C5とD5は候補順に並び、HumanSLの確率は等しい。
	policy[2], policy[3] = .5, .5
	for _, test := range []struct {
		name  string
		score float64
		want  string
	}{
		{"同点なら先の候補", 0, "C5"},
		{"後の候補が損なら後の候補", -1, "D5"},
	} {
		t.Run(test.name, func(t *testing.T) {
			analyzer := rankedAnalysisStub(func(request RankedAnalysisRequest) RankedAnalysis {
				if len(request.AfterMoves) > 0 {
					return RankedAnalysis{AfterMoveScores: []float64{0, test.score}}
				}
				return RankedAnalysis{
					Summary: Summary{Visits: rankedVisits, Ownership: make([]float64, 25),
						Candidates: []CandidateSummary{{Move: "C5"}}},
					Policy: policy, HumanPolicy: policy,
				}
			})
			selection, err := selectRankedMove(t.Context(), analyzer, position, 50, func() float64 {
				return math.Nextafter(.5, 0)
			})
			if err != nil {
				t.Fatal(err)
			}
			if selection.SelectedMove != test.want {
				t.Fatalf("着手 = %s、期待値 = %s", selection.SelectedMove, test.want)
			}
		})
	}
}

func Test損失評価の候補を累積重みの境界で打ち切る(t *testing.T) {
	for _, test := range []struct {
		name   string
		weight float64
		count  int
	}{
		{"境界の直前", math.Nextafter(rankedEvaluationMass, 0), 2},
		{"境界ちょうど", rankedEvaluationMass, 1},
		{"境界の直後", math.Nextafter(rankedEvaluationMass, 1), 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidates := rankedEvaluationCandidates([]game.AICandidate{
				{Coordinate: "A1", Weight: 1 - test.weight},
				{Coordinate: "B1", Weight: test.weight},
			})
			if len(candidates) != test.count || candidates[0].Coordinate != "B1" {
				t.Fatalf("評価対象 = %+v、期待する候補数 = %d", candidates, test.count)
			}
		})
	}
}

func Test推定目差を損する候補の重みが増える(t *testing.T) {
	candidates := []game.AICandidate{{Weight: 1}, {Weight: 1}, {Weight: 1}, {Weight: 1}}
	applyRankedLossWeights(candidates, []float64{0, 1, -1, -100}, 30)
	if candidates[0].Weight != 1 || candidates[1].Weight != 1 ||
		candidates[2].Weight <= 1 || candidates[3].Weight >= candidates[2].Weight {
		t.Fatalf("補正後の候補 = %+v", candidates)
	}
}

func Test離れた候補の距離補正を未確定地で緩める(t *testing.T) {
	position := game.Snapshot{BoardSize: 19, Stones: map[string]string{"D4": "B"}}
	last, _ := coordinate.Point("D4", position.BoardSize)
	ownership := make([]float64, 19*19)
	for _, move := range []string{"E4", "Q4"} {
		point, _ := coordinate.Point(move, position.BoardSize)
		ownership[point] = 1
	}
	candidates := []game.AICandidate{
		{Coordinate: "E4", Weight: 1},
		{Coordinate: "Q4", Weight: 1},
		{Coordinate: "D16", Weight: 1},
	}
	applyRankedDistanceWeights(position, candidates, 21, last, ownership)
	near, settled, unsettled := candidates[0].Weight, candidates[1].Weight, candidates[2].Weight
	if !(0 < settled && settled < near && near < 1 && settled < unsettled && unsettled <= 1) {
		t.Fatalf("距離補正後の候補 = %+v", candidates)
	}
}

func Test候補の重みの比に従って抽選する(t *testing.T) {
	candidates := []game.AICandidate{
		{Coordinate: "A1", Weight: 1},
		{Coordinate: "B1", Weight: 3},
	}
	if left, right := drawRankedCandidate(candidates, .24), drawRankedCandidate(candidates, .25); left != "A1" || right != "B1" {
		t.Fatalf("抽選境界前後の着手 = %s、%s", left, right)
	}
}

func Test定石補正後に全候補から一度抽選する(t *testing.T) {
	position := game.Snapshot{BoardSize: 5, CurrentPlayer: "W"}
	policy := make([]float64, 26)
	policy[0], policy[24] = .5, .5
	analyzer := rankedAnalysisStub(func(request RankedAnalysisRequest) RankedAnalysis {
		if len(request.AfterMoves) > 0 {
			if request.AfterMoveVisits != 8 {
				t.Fatalf("定石候補の評価訪問数 = %d", request.AfterMoveVisits)
			}
			return RankedAnalysis{AfterMoveScores: []float64{0, 0}}
		}
		return RankedAnalysis{
			Summary: Summary{Visits: rankedVisits, Ownership: make([]float64, 25),
				Candidates: []CandidateSummary{{Move: "A5"}}},
			Policy: policy, HumanPolicy: policy,
		}
	})
	draws := 0
	selection, err := selectRankedMove(t.Context(), analyzer, position, 20, func() float64 {
		draws++
		return .49
	}, joseki.PlayMatch{Votes: map[string]int{"E1": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if selection.SelectedMove != "E1" || draws != 1 {
		t.Fatalf("着手 = %s、乱数の取得回数 = %d", selection.SelectedMove, draws)
	}
}

func Test新王道進行で同梱の悪手を抽選前に減点する(t *testing.T) {
	catalog, err := joseki.Load("")
	if err != nil {
		t.Fatal(err)
	}
	session, err := game.NewConfiguredSession("新・王道進行", 9, 7.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range []string{"F5", "D5", "E3"} {
		if _, err := session.Play(move); err != nil {
			t.Fatal(err)
		}
	}
	position := session.Snapshot()
	candidates := []game.AICandidate{{Coordinate: "F6", Weight: 1}, {Coordinate: "A1", Weight: 1}}
	if err := applyJosekiWeights(t.Context(), nil, position, candidates, "A1", 20, catalog.MatchPlay(position)); err != nil {
		t.Fatal(err)
	}
	if candidates[0].Weight != 0.8 || candidates[1].Weight != 1 {
		t.Fatalf("補正後の候補 = %+v", candidates)
	}
}

func Test定石手の割合と典型性の配分を隅ごとに適用する(t *testing.T) {
	position := game.Snapshot{BoardSize: 19}
	candidates := []game.AICandidate{
		{Coordinate: "Q16", Weight: 1},
		{Coordinate: "R16", Weight: 2},
		{Coordinate: "Q17", Weight: 9},
		{Coordinate: "D4", Weight: 1},
		{Coordinate: "C4", Weight: 1},
	}
	match := joseki.PlayMatch{
		Votes:   map[string]int{"Q16": 1, "R16": 1, "D4": 1},
		Corners: map[string]int{"Q16": 18, "R16": 18, "D4": 342},
		Typicality: []joseki.TypicalMove{
			{Coordinate: "Q16", Group: "Q16", Weight: 3},
			{Coordinate: "R16", Group: "Q16", Weight: 1},
		},
	}
	analyzer := rankedAnalysisStub(func(request RankedAnalysisRequest) RankedAnalysis {
		return RankedAnalysis{AfterMoveScores: make([]float64, len(request.AfterMoves))}
	})
	if err := applyJosekiWeights(t.Context(), analyzer, position, candidates, "Q16", 50, match); err != nil {
		t.Fatal(err)
	}

	upperRight := candidates[0].Weight + candidates[1].Weight
	lowerLeft := candidates[3].Weight
	checks := []struct {
		name      string
		got, want float64
	}{
		{"右上の定石手の割合", upperRight / (upperRight + candidates[2].Weight), 0.9635372585008717},
		{"右上の定石手内の配分", candidates[0].Weight / upperRight, .7495661611027725},
		{"左下の定石手の割合", lowerLeft / (lowerLeft + candidates[4].Weight), 0.9756915056672478},
	}
	for _, check := range checks {
		if math.Abs(check.got-check.want) > 1e-12 {
			t.Errorf("%s = %g、期待値 %g", check.name, check.got, check.want)
		}
	}
}

// 低級位ほど定石外の手の基礎重みが増えても、定石手の最終割合を下げない。
func Test低級位では定石外の基礎重みが増えても定石手の割合を引き上げる(t *testing.T) {
	position := game.Snapshot{BoardSize: 9}
	match := joseki.PlayMatch{Votes: map[string]int{"C7": 1, "E6": -1}}
	previous := 0.0
	for _, test := range []struct {
		rank              int
		otherWeight, want float64
	}{
		{-8, 3, 0.3616636588257379},
		{20, 5, 0.6544486554792397},
		{30, 10, 0.7900952155481709},
		{39, 24, 0.8850860372264379},
		{40, 25, 0.8936616473955559},
		{41, 26, 0.9016909873184877},
		{50, 100, 0.9519832210711068},
	} {
		candidates := []game.AICandidate{
			{Coordinate: "C7", Weight: 1},
			{Coordinate: "E6", Weight: test.otherWeight},
		}
		if err := applyJosekiWeights(t.Context(), nil, position, candidates, "C7", test.rank, match); err != nil {
			t.Fatal(err)
		}
		got := candidates[0].Weight / (candidates[0].Weight + candidates[1].Weight)
		if math.Abs(got-test.want) > 1e-12 || got <= previous {
			t.Errorf("段級位尺度%dの定石手の割合 = %g、期待値 = %g、前の割合 = %g", test.rank, got, test.want, previous)
		}
		previous = got
	}
}
