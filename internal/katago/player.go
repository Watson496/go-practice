package katago

import (
	"context"
	"crypto/sha256"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand"
	"os"
	"sort"
	"strings"

	"go-practice/internal/ailevel"
	"go-practice/internal/game"
	"go-practice/internal/joseki"
)

type Player struct {
	Options Options
}

// PositionAnalyzer はKataGoへ局面解析を要求する境界を表す。
type PositionAnalyzer interface {
	AnalyzePosition(context.Context, game.Snapshot, int) (Summary, error)
	AnalysisVersion() string
}

const (
	// MinimumResultVisitsは有効なKataGo解析結果に必要な探索数を表す。
	MinimumResultVisits = 1
)

func (player Player) AnalysisVersion() string {
	parts := []string{
		fmt.Sprintf(
			"perspective=black;ko=%s;scoring=%s;suicide=%t;whiteHandicapBonus=%s",
			applicationRules.Ko,
			applicationRules.Scoring,
			applicationRules.Suicide,
			applicationRules.WhiteHandicapBonus,
		),
		analysisFileVersion("binary", player.Options.BinaryPath),
		analysisFileVersion("model", player.Options.ModelPath),
		analysisFileVersion("config", player.Options.ConfigPath),
		analysisTextVersion("override", player.Options.OverrideConfig),
	}
	return strings.Join(parts, "|")
}

func analysisTextVersion(kind, value string) string {
	fingerprint := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%s:%x", kind, fingerprint[:8])
}

func analysisFileVersion(kind, path string) string {
	prefix := analysisTextVersion(kind, path)
	info, err := os.Stat(path)
	if err != nil {
		return prefix + ":unavailable"
	}
	return fmt.Sprintf("%s:%d:%d", prefix, info.Size(), info.ModTime().UnixNano())
}

// SelectMoveDetails は指定した段級位のAIの着手を選ぶ。
func SelectMoveDetails(ctx context.Context, analyzer PositionAnalyzer, position game.Snapshot, level int, matches ...joseki.PlayMatch) (AIMoveSelection, error) {
	rank, ok := ailevel.Rank(level)
	if !ok {
		return AIMoveSelection{}, ailevel.Validate(level)
	}
	ranked, ok := analyzer.(RankedPositionAnalyzer)
	if !ok {
		return AIMoveSelection{}, fmt.Errorf("段級位AIの解析を利用できません")
	}
	random := rand.New(rand.NewSource(positionSeed(position)))
	return selectRankedMove(ctx, ranked, position, rank, random.Float64, matches...)
}

func (player Player) AnalyzePosition(ctx context.Context, position game.Snapshot, visits int) (Summary, error) {
	slog.Debug("局面解析要求を作成します", "game_id", position.ID, "node_id", position.CurrentNodeID, "current_player", position.CurrentPlayer, "moves", len(position.Moves), "visits", visits)
	if visits < MinimumResultVisits {
		return Summary{}, fmt.Errorf("visitsは%d以上にしてください", MinimumResultVisits)
	}
	request := positionQuery(position, "game-position", visits)
	request.IncludeOwnership = true
	result, err := analyze(ctx, player.Options, request)
	if err != nil {
		return Summary{}, err
	}
	summary, err := summarize(result, 0)
	if err != nil {
		return Summary{}, fmt.Errorf("局面の解析結果を要約できません：%w", err)
	}
	if err := ValidateSummaryForPosition(summary, position.BoardSize, len(position.Moves), position.CurrentPlayer); err != nil {
		return Summary{}, fmt.Errorf("局面の解析結果が要求と一致しません：%w", err)
	}
	return summary, nil
}

func positionQuery(position game.Snapshot, id string, visits int) query {
	moves, initialStones := positionMoves(position)
	return query{
		ID: id, InitialStones: initialStones, InitialPlayer: position.InitialPlayer,
		Moves: moves, Rules: applicationRules, Komi: position.Komi,
		BoardXSize: position.BoardSize, BoardYSize: position.BoardSize,
		AnalyzeTurns: []int{len(moves)}, MaxVisits: visits,
	}
}

func positionMoves(position game.Snapshot) ([]move, []move) {
	moves := make([]move, 0, len(position.Moves))
	for _, played := range position.Moves {
		moves = append(moves, move{played.Color, played.Coordinate})
	}
	initialStones := make([]move, 0, len(position.SetupStones))
	for coordinate, color := range position.SetupStones {
		initialStones = append(initialStones, move{color, coordinate})
	}
	sort.Slice(initialStones, func(i, j int) bool { return initialStones[i][1] < initialStones[j][1] })
	return moves, initialStones
}

func positionSeed(position game.Snapshot) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(position.ID))
	for _, move := range position.Moves {
		_, _ = hash.Write([]byte(move.Color + ":" + move.Coordinate + ","))
	}
	return int64(hash.Sum64())
}
