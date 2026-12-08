package katago

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/joseki"
)

const rankedEvaluationMass = .99

const (
	rankedVisits       = 64
	weakestHumanSLRank = 20
)

var ErrNoPlayableCandidate = errors.New("打てる候補手がありません")

type AIMoveSelection struct {
	AnalysisVisits   int
	EngineMove       string
	SelectedMove     string
	CandidateRecords []game.AICandidate
}

// Candidates は着手候補と抽選に用いた重みを返す。
func (selection AIMoveSelection) Candidates() []game.AICandidate {
	return append([]game.AICandidate{}, selection.CandidateRecords...)
}

// RankedAnalysisRequest は着手選択に必要なKataGoの解析を指定する。
type RankedAnalysisRequest struct {
	Profile         string
	AfterMoves      []string
	AfterMoveVisits int
	AllowedMoves    []string
}

// RankedAnalysis は着手選択に使う解析結果を保持する。
type RankedAnalysis struct {
	Summary             Summary
	Policy, HumanPolicy []float64
	AfterMoveScores     []float64
	policyError         error
}

// RankedPositionAnalyzer は段級位AIが使う外部解析の境界を表す。
type RankedPositionAnalyzer interface {
	AnalyzeRankedPosition(context.Context, game.Snapshot, RankedAnalysisRequest) (RankedAnalysis, error)
}

func selectRankedMove(ctx context.Context, analyzer RankedPositionAnalyzer, position game.Snapshot, rank int, draw func() float64, matches ...joseki.PlayMatch) (AIMoveSelection, error) {
	size := position.BoardSize
	profile := "rank_" + strconv.Itoa(min(rank, weakestHumanSLRank)) + "k"
	if rank <= 0 {
		profile = "rank_" + strconv.Itoa(1-rank) + "d"
	}
	analysis, err := analyzer.AnalyzeRankedPosition(ctx, position, RankedAnalysisRequest{Profile: profile})
	if err != nil {
		return AIMoveSelection{}, err
	}
	summary := analysis.Summary
	if len(summary.Candidates) == 0 {
		return AIMoveSelection{}, fmt.Errorf("KataGoの解析結果に候補手がありません")
	}
	if summary.Visits < MinimumResultVisits {
		return AIMoveSelection{}, fmt.Errorf("AIのvisitsが不正です")
	}
	top := summary.Candidates[0].Move
	selected := AIMoveSelection{EngineMove: top, SelectedMove: "pass", AnalysisVisits: rankedVisits}
	opening := position.CurrentPlayer == "B" && len(position.SetupStones) == 0 && len(position.Moves) == 0
	enginePass := !opening && strings.EqualFold(top, "pass")
	replyToPass := len(position.Moves) > 0 && strings.EqualFold(position.Moves[len(position.Moves)-1].Coordinate, "pass")
	if enginePass && replyToPass {
		return selected, nil
	}
	if analysis.policyError != nil {
		return AIMoveSelection{}, analysis.policyError
	}
	policy, human := analysis.Policy, analysis.HumanPolicy
	if len(policy) != size*size+1 || len(human) != len(policy) || len(summary.Ownership) != size*size {
		return AIMoveSelection{}, fmt.Errorf("KataGoの着手確率または地の推定の点数が盤の大きさと一致しません")
	}
	var candidates []game.AICandidate
	for i, probability := range human[:size*size] {
		if probability <= 0 || policy[i] < 0 || (opening && (i%size < size/2 || i/size > (size-1)/2)) {
			continue
		}
		candidates = append(candidates, game.AICandidate{Coordinate: coordinate.FromPoint(i, size), Weight: math.Pow(probability, 1.2)})
	}
	if len(candidates) == 0 {
		if enginePass {
			return selected, nil
		}
		return AIMoveSelection{}, ErrNoPlayableCandidate
	}
	last := -1
	for i := len(position.Moves) - 1; i >= 0; i-- {
		if point, ok := coordinate.Point(position.Moves[i].Coordinate, size); ok {
			last = point
			break
		}
	}
	if rank > weakestHumanSLRank {
		candidates = rankedEvaluationCandidates(candidates)
		moves := make([]string, len(candidates))
		for i, candidate := range candidates {
			moves[i] = candidate.Coordinate
		}
		evaluation, err := analyzer.AnalyzeRankedPosition(ctx, position, RankedAnalysisRequest{AfterMoves: moves})
		if err != nil {
			return AIMoveSelection{}, err
		}
		if len(evaluation.AfterMoveScores) != len(candidates) {
			return AIMoveSelection{}, fmt.Errorf("KataGoの候補手評価の件数が一致しません")
		}
		applyRankedLossWeights(candidates, evaluation.AfterMoveScores, rank)
	}
	if last >= 0 {
		applyRankedDistanceWeights(position, candidates, rank, last, summary.Ownership)
	}
	if enginePass {
		var passProbability float64
		candidates, passProbability = firstPassCandidates(position, candidates, rank)
		if draw() < passProbability {
			selected.CandidateRecords = candidates
			return selected, nil
		}
	}
	if len(matches) != 0 && !enginePass && !replyToPass {
		if err := applyJosekiWeights(ctx, analyzer, position, candidates, top, rank, matches[0]); err != nil {
			return AIMoveSelection{}, err
		}
	}
	selected.CandidateRecords = candidates
	selected.SelectedMove = drawRankedCandidate(candidates, draw())
	if replyToPass {
		comparison, err := analyzer.AnalyzeRankedPosition(ctx, position, RankedAnalysisRequest{AllowedMoves: []string{selected.SelectedMove, "pass"}})
		if err != nil {
			return AIMoveSelection{}, err
		}
		selected.SelectedMove = rankedReplyToPass(selected.SelectedMove, comparison.Summary.Candidates)
	}
	return selected, nil
}

func rankedRadius(rank, size int) float64 {
	return (3.4 + 1.5*math.Pow(math.Log1p(math.Exp((18-float64(rank))/4)), 1.35)) * math.Sqrt(float64(size-1)/18)
}

func rankedEvaluationCandidates(options []game.AICandidate) []game.AICandidate {
	slices.SortStableFunc(options, func(a, b game.AICandidate) int {
		if a.Weight > b.Weight {
			return -1
		}
		if a.Weight < b.Weight {
			return 1
		}
		return 0
	})
	total := 0.0
	for _, option := range options {
		total += option.Weight
	}
	mass := 0.0
	for i, option := range options {
		mass += option.Weight
		if mass >= rankedEvaluationMass*total {
			options = options[:i+1]
			break
		}
	}
	return options
}

func applyRankedLossWeights(options []game.AICandidate, scores []float64, rank int) {
	strength := 1.6 * float64(rank-weakestHumanSLRank)
	scale := 1.5 + 2.5*math.Log1p(strength)
	for i := range options {
		if scores[0] > scores[i] {
			loss := scores[0] - scores[i]
			options[i].Weight *= 1 + strength*(-math.Expm1(-math.Pow(loss/.5, 2)))*math.Exp(-loss/scale)
		}
	}
}

func applyRankedDistanceWeights(position game.Snapshot, options []game.AICandidate, rank, last int, ownership []float64) {
	size := position.BoardSize
	stones := make([]int, 0, len(position.Stones))
	for stone := range position.Stones {
		if point, ok := coordinate.Point(stone, size); ok {
			stones = append(stones, point)
		}
	}
	radius, openRadius := rankedRadius(rank, size), rankedRadius(21, size)
	for i := range options {
		point, _ := coordinate.Point(options[i].Coordinate, size)
		near := math.Exp2(-squaredDistance(point, last, size) / (radius * radius))
		if len(stones) > 0 {
			nearest := nearestSquaredDistance(point, stones, size)
			space := min(1, max(0, (math.Sqrt(nearest)/openRadius-.5)/1.5))
			unsettled := min(1, max(0, (.9-math.Abs(ownership[point]))/.6))
			near += (1 - near) * space * unsettled
		}
		options[i].Weight *= near
	}
}

func drawRankedCandidate(candidates []game.AICandidate, fraction float64) string {
	total := 0.0
	for _, candidate := range candidates {
		total += candidate.Weight
	}
	draw := fraction * total
	for _, candidate := range candidates {
		draw -= candidate.Weight
		if draw < 0 {
			return candidate.Coordinate
		}
	}
	return candidates[len(candidates)-1].Coordinate
}

func nearestSquaredDistance(point int, stones []int, size int) float64 {
	nearest := math.Inf(1)
	for _, stone := range stones {
		nearest = min(nearest, squaredDistance(point, stone, size))
	}
	return nearest
}

func squaredDistance(a, b, size int) float64 {
	dx, dy := a%size-b%size, a/size-b/size
	return float64(dx*dx + dy*dy)
}
