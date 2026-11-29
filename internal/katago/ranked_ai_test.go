package katago

import (
	"context"
	"fmt"
	"math"
	"testing"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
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

type passReplyAnalysis struct {
	score  float64
	visits int
}

func (analysis passReplyAnalysis) AnalyzeRankedPosition(_ context.Context, position game.Snapshot, request RankedAnalysisRequest) (RankedAnalysis, error) {
	if request.Profile != "" {
		policy := make([]float64, position.BoardSize*position.BoardSize+1)
		point, _ := coordinate.Point("C3", position.BoardSize)
		policy[point] = 1
		return RankedAnalysis{
			Summary: Summary{Visits: 64, Ownership: make([]float64, len(policy)-1),
				Candidates: []CandidateSummary{{Move: "C3"}}},
			Policy: policy, HumanPolicy: policy,
		}, nil
	}
	if len(request.AllowedMoves) != 2 || request.AllowedMoves[0] != "C3" || request.AllowedMoves[1] != "pass" {
		return RankedAnalysis{}, fmt.Errorf("比較対象の候補 = %v", request.AllowedMoves)
	}
	return RankedAnalysis{Summary: Summary{Candidates: []CandidateSummary{
		{Move: "C3", ScoreLead: analysis.score, Visits: analysis.visits},
		{Move: "pass", ScoreLead: 3, Visits: 2},
	}}}, nil
}

func Test相手のパスに返す手を盤上の候補との目差で決める(t *testing.T) {
	session, err := game.NewConfiguredSession("パスへの応手", 5, 5.5, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Play("pass"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		score  float64
		visits int
		want   string
	}{
		{"境界未満", 3.125, 2, "pass"},
		{"境界ちょうど", 3.25, 2, "pass"},
		{"境界を超える", 3.375, 2, "C3"},
		{"探索数が不足する", 3.125, 1, "C3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			selection, err := selectRankedMove(t.Context(), passReplyAnalysis{test.score, test.visits}, session.Snapshot(), 20)
			if err != nil {
				t.Fatal(err)
			}
			if selection.SelectedMove != test.want {
				t.Fatalf("応手 = %s、期待値 = %s", selection.SelectedMove, test.want)
			}
		})
	}
}
