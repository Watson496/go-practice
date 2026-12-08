package katago

import (
	"context"
	"fmt"
	"slices"

	"go-practice/internal/game"
)

func (player Player) AnalyzeRankedPosition(ctx context.Context, position game.Snapshot, analysis RankedAnalysisRequest) (RankedAnalysis, error) {
	if player.Options.HumanModelPath == "" {
		return RankedAnalysis{}, fmt.Errorf("段級位AIを使うにはKataGoのHumanSLモデルを指定してください")
	}
	request := positionQuery(position, "ranked", rankedVisits)
	if len(analysis.AfterMoves) > 0 {
		queries := make([]query, len(analysis.AfterMoves))
		for i, coordinate := range analysis.AfterMoves {
			q := request
			q.ID, q.MaxVisits = coordinate, analysis.AfterMoveVisits
			if q.MaxVisits == 0 {
				q.MaxVisits = 4
			}
			q.OverrideSettings = map[string]any{"ignorePreRootHistory": false}
			q.Moves = append(slices.Clone(request.Moves), move{position.CurrentPlayer, coordinate})
			q.AnalyzeTurns = []int{len(q.Moves)}
			queries[i] = q
		}
		results, err := analyzeBatch(ctx, player.Options, queries)
		if err != nil {
			return RankedAnalysis{}, err
		}
		scores := make([]float64, len(results))
		for i, raw := range results {
			root, _ := raw["rootInfo"].(map[string]any)
			score, err := requiredFiniteNumber(root, "scoreLead")
			if err != nil {
				return RankedAnalysis{}, err
			}
			scores[i] = scoreForPlayer(score, position.CurrentPlayer)
		}
		return RankedAnalysis{AfterMoveScores: scores}, nil
	}
	if analysis.Profile != "" {
		request.IncludePolicy, request.IncludeOwnership = true, true
		request.OverrideSettings = map[string]any{"humanSLProfile": analysis.Profile, "ignorePreRootHistory": false}
	}
	if len(analysis.AllowedMoves) > 0 {
		request.AllowMoves = []allowedMoves{{Player: position.CurrentPlayer, Moves: analysis.AllowedMoves, UntilDepth: 1}}
	}
	raw, err := analyze(ctx, player.Options, request)
	if err != nil {
		return RankedAnalysis{}, err
	}
	summary, err := summarize(raw, 0)
	if err != nil {
		return RankedAnalysis{}, err
	}
	output := RankedAnalysis{Summary: summary}
	if analysis.Profile != "" {
		if err := ValidateSummaryForPosition(summary, position.BoardSize, len(position.Moves), position.CurrentPlayer); err != nil {
			return RankedAnalysis{}, err
		}
		output.Policy, output.policyError = optionalNumberSlice(raw, "policy", -1, 1)
		if output.policyError == nil {
			output.HumanPolicy, output.policyError = optionalNumberSlice(raw, "humanPolicy", -1, 1)
		}
	}
	return output, nil
}
