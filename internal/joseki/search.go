package joseki

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"go-practice/internal/apicontract"
	"go-practice/internal/coordinate"
	"go-practice/internal/game"
)

const searchPageSize = 20
const searchNextMoveLimit = 8
const searchPreviewRuneLimit = 160

var (
	errTooManySearchMoves    = errors.New("検索する着手列が長すぎます")
	errMissingSearchContext  = errors.New("開始局面には基準となるcontextIdが必要です")
	errSearchContextConflict = errors.New("実戦局面と仮の局面は同時に指定できません")
	errEmptyTextSearch       = errors.New("空白以外の文字を含む検索語句を指定してください")
	errInvalidTextSearch     = errors.New("語句検索に盤面、着手列、比較範囲は指定できません")
	errEmptySearchMoves      = errors.New("検索する着手列に着手がありません")
	errSearchMovesWithBoard  = errors.New("手順検索には盤面や手番を指定できません")
)

type Search struct {
	EndStones map[string]string
	EndTurn   string
	BoardSize int
	Stones    map[string]string
	Turn      string
	Moves     []game.Move
	Region    []string
	Text      string
	Offset    int
}

type Reference = apicontract.JosekiReference

type Hit struct {
	FinalPositionMatchesInComparedRegion bool             `json:"finalPositionMatchesInComparedRegion,omitempty"`
	Reference                            Reference        `json:"reference"`
	Source                               string           `json:"source"`
	SourceBoardSize                      int              `json:"sourceBoardSize"`
	Scope                                string           `json:"scope,omitempty"`
	Name                                 string           `json:"name,omitempty"`
	Preview                              string           `json:"preview,omitempty"`
	Next                                 []game.Move      `json:"next,omitempty"`
	MatchedMoveIndices                   []int            `json:"matched,omitempty"`
	InterveningMoveIndices               []int            `json:"intervening,omitempty"`
	OtherSources                         []Citation       `json:"otherSources,omitempty"`
	MatchedSourceNodes                   []int            `json:"matchedSource,omitempty"`
	InterveningCaptures                  map[int][]string `json:"interveningCaptures,omitempty"`
	FirstUnmatchedMoveIndex              *int             `json:"firstUnmatched,omitempty"`
}

type SearchResult struct {
	Hits       []Hit       `json:"hits"`
	Compared   []string    `json:"compared,omitempty"`
	NextOffset int         `json:"nextOffset,omitempty"`
	LoadErrors []LoadError `json:"loadErrors,omitempty"`
}

var textAliases = strings.NewReplacer("三々", "三三", "掛かり", "カカリ", "かかり", "カカリ")

func normalize(text string) string {
	text = textAliases.Replace(norm.NFKC.String(text))
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

type searchMode int

const (
	boardSearch searchMode = iota
	textSearch
	moveSearch
)

type validatedSearch struct {
	mode   searchMode
	text   string
	board  []byte
	points []int
}

func (input Search) mode() searchMode {
	switch {
	case input.Text != "":
		return textSearch
	case input.Moves != nil:
		return moveSearch
	default:
		return boardSearch
	}
}

func (input Search) hasBoardPosition() bool {
	return input.Turn != "" || input.Stones != nil
}

// ValidateContext は棋譜上の局面と検索条件を組み合わせられるかを検証する。
func (input Search) ValidateContext(contextID, fromNodeID string) error {
	if contextID == "" {
		if fromNodeID != "" {
			return errMissingSearchContext
		}
		return nil
	}
	if input.mode() != boardSearch || input.hasBoardPosition() || input.BoardSize != 0 {
		return errSearchContextConflict
	}
	return nil
}

func (input Search) validate() (validatedSearch, error) {
	result := validatedSearch{mode: input.mode()}
	if input.Offset < 0 {
		return result, fmt.Errorf("検索の開始位置が不正です")
	}
	if len(input.Moves) > apicontract.MaximumJosekiSequenceSize {
		return result, errTooManySearchMoves
	}
	position := BoardComparison{BoardSize: input.BoardSize, Stones: input.Stones, Turn: input.Turn, Region: input.Region}
	switch result.mode {
	case textSearch:
		result.text = normalize(input.Text)
		if result.text == "" {
			return result, errEmptyTextSearch
		}
		if input.Moves != nil || input.hasBoardPosition() || input.BoardSize != 0 || len(input.Region) > 0 {
			return result, errInvalidTextSearch
		}
	case moveSearch:
		if input.hasBoardPosition() {
			return result, errSearchMovesWithBoard
		}
		if len(input.Moves) == 0 {
			return result, errEmptySearchMoves
		}
		points, err := position.validateRegion()
		if err != nil {
			return result, err
		}
		result.points = points
		for _, m := range input.Moves {
			_, ok := coordinate.Point(m.Coordinate, input.BoardSize)
			if !ok && m.Coordinate != "pass" || !game.IsColor(m.Color) {
				return result, fmt.Errorf("着手%qが不正です", m.Coordinate)
			}
		}
	case boardSearch:
		var err error
		result.board, result.points, err = position.validate()
		return result, err
	}
	return result, nil
}

func (catalog *Catalog) Search(ctx context.Context, input Search) (SearchResult, error) {
	result := SearchResult{Hits: []Hit{}, LoadErrors: catalog.Errors}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	query, err := input.validate()
	if err != nil {
		return result, err
	}
	points := query.points
	var finalBoard []byte
	if query.mode == moveSearch && input.EndTurn != "" {
		finalPosition := BoardComparison{BoardSize: input.BoardSize, Turn: input.EndTurn, Stones: input.EndStones}
		finalBoard, _, err = finalPosition.validate()
		if err != nil {
			return result, err
		}
	}
	var selected []int
	if query.mode != textSearch {
		selected = comparisonPoints(points, input.BoardSize)
		for _, p := range selected {
			result.Compared = append(result.Compared, coordinate.FromPoint(p, input.BoardSize))
		}
	}
	restrictToRegion := len(points) > 0
	var regionCoordinates map[string]bool
	var moveIndices []int
	if query.mode == moveSearch {
		if restrictToRegion {
			regionCoordinates = make(map[string]bool, len(result.Compared))
			for _, c := range result.Compared {
				regionCoordinates[c] = true
			}
		}
		for i, m := range input.Moves {
			if !restrictToRegion || regionCoordinates[m.Coordinate] {
				moveIndices = append(moveIndices, i)
			}
		}
		if len(moveIndices) == 0 {
			return result, fmt.Errorf("指定範囲内に検索対象の着手がありません")
		}
	}
	mappings := make(map[int][]transform)
	var hits []Hit
	for position, err := range catalog.positions(ctx) {
		if err != nil {
			return result, err
		}
		fileID, nodeID := position.file, position.node
		file := catalog.files[fileID]
		node := file.nodes[nodeID]
		if query.mode == textSearch {
			matches := node.Parent < 0 &&
				(strings.Contains(normalize(node.Name), query.text) || strings.Contains(normalize(file.name), query.text))
			if !matches {
				matches = slices.ContainsFunc(node.Properties, func(prop game.SGFProperty) bool {
					switch prop.Ident {
					case "N", "C", "GC":
						return slices.ContainsFunc(prop.Values, func(value string) bool {
							return strings.Contains(normalize(value), query.text)
						})
					default:
						return false
					}
				})
			}
			if matches {
				t := transform{source: node.BoardSize, target: node.BoardSize}
				hits = append(hits, catalog.hit(fileID, nodeID, t))
			}
			continue
		}
		if restrictToRegion && file.scopeFor(node) == scopeWhole {
			continue
		}
		if _, ok := mappings[node.BoardSize]; !ok {
			mappings[node.BoardSize] = transforms(node.BoardSize, input.BoardSize, points)
		}
		for _, t := range mappings[node.BoardSize] {
			if query.mode == moveSearch {
				matched, sourceNodes := matchMoves(file, nodeID, t, input.Moves, moveIndices, regionCoordinates, restrictToRegion)
				finalPositionMatchesInComparedRegion := finalBoard != nil && t.color(node.Turn) == input.EndTurn && matchBoard(node.Board, finalBoard, selected, t)
				if len(matched) == 0 && !finalPositionMatchesInComparedRegion {
					continue
				}
				hit := catalog.hit(fileID, nodeID, t)
				hit.MatchedMoveIndices, hit.MatchedSourceNodes, hit.FinalPositionMatchesInComparedRegion = matched, sourceNodes, finalPositionMatchesInComparedRegion
				if len(matched) == 0 {
					hits = append(hits, hit)
					continue
				}
				if len(matched) < len(moveIndices) {
					next := moveIndices[len(matched)]
					hit.FirstUnmatchedMoveIndex = &next
				}
				for i := matched[0]; i < len(input.Moves) && (hit.FirstUnmatchedMoveIndex == nil || i < *hit.FirstUnmatchedMoveIndex); i++ {
					if !slices.Contains(matched, i) {
						hit.InterveningMoveIndices = append(hit.InterveningMoveIndices, i)
						for _, capture := range input.Moves[i].Captured {
							if regionCoordinates[capture] {
								if hit.InterveningCaptures == nil {
									hit.InterveningCaptures = make(map[int][]string)
								}
								hit.InterveningCaptures[i] = append(hit.InterveningCaptures[i], capture)
							}
						}
					}
				}
				hits = append(hits, hit)
			} else if t.color(node.Turn) == input.Turn && matchBoard(node.Board, query.board, selected, t) {
				hits = append(hits, catalog.hit(fileID, nodeID, t))
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if query.mode == moveSearch {
		slices.SortStableFunc(hits, func(a, b Hit) int { return len(b.MatchedMoveIndices) - len(a.MatchedMoveIndices) })
	}
	if query.mode != textSearch {
		hits, err = catalog.groupHits(ctx, hits)
		if err != nil {
			return result, err
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	start := min(input.Offset, len(hits))
	end := min(start+searchPageSize, len(hits))
	result.Hits = append(result.Hits, hits[start:end]...)
	if end < len(hits) {
		result.NextOffset = end
	}
	return result, nil
}

type catalogPosition struct{ file, node int }

func (catalog *Catalog) positions(ctx context.Context) iter.Seq2[catalogPosition, error] {
	return func(yield func(catalogPosition, error) bool) {
		for fileID, file := range catalog.files {
			for nodeID := range file.nodes {
				if err := ctx.Err(); err != nil {
					yield(catalogPosition{}, err)
					return
				}
				if !yield(catalogPosition{file: fileID, node: nodeID}, nil) {
					return
				}
			}
		}
	}
}

func matchBoard(source string, target []byte, points []int, t transform) bool {
	for _, p := range points {
		color := t.colorByte(source[t.inverse(p)])
		if target[p] != color {
			return false
		}
	}
	return true
}

func matchMoves(file source, nodeID int, t transform, moves []game.Move, moveIndices []int, regionCoordinates map[string]bool, restrictToRegion bool) ([]int, []int) {
	if file.nodes[nodeID].Move == nil {
		return nil, nil
	}
	last := t.coord(file.nodes[nodeID].Move.Coordinate)
	if last == "" {
		return nil, nil
	}
	for length := len(moveIndices); length > 0; length-- {
		lastMove := moves[moveIndices[length-1]]
		if lastMove.Coordinate != last || lastMove.Color != t.color(file.nodes[nodeID].Move.Color) {
			continue
		}
		index := length - 1
		sourceNodes := make([]int, length)
		for id := nodeID; id >= 0; id = file.nodes[id].Parent {
			m := file.nodes[id].Move
			if m == nil {
				continue
			}
			position := t.coord(m.Coordinate)
			if restrictToRegion && !regionCoordinates[position] {
				continue
			}
			want := moves[moveIndices[index]]
			if want.Coordinate != position || want.Color != t.color(m.Color) {
				break
			}
			sourceNodes[index] = id
			index--
			if index < 0 {
				return moveIndices[:length], sourceNodes
			}
		}
	}
	return nil, nil
}

func (catalog *Catalog) hit(fileID, nodeID int, t transform) Hit {
	file := catalog.files[fileID]
	node := file.nodes[nodeID]
	comment := []rune(node.Comment)
	return Hit{Reference: Reference{File: fileID, Node: nodeID, BoardSize: t.target, Symmetry: t.symmetry, XOffset: t.xOffset, YOffset: t.yOffset, SwapColors: t.flipped},
		Source: file.name, SourceBoardSize: node.BoardSize, Scope: file.scopeFor(node), Name: node.Name, Preview: string(comment[:min(len(comment), searchPreviewRuneLimit)]), Next: nextMoves(file, nodeID, t, searchNextMoveLimit)}
}

func nextMoves(file source, id int, t transform, limit int) []game.Move {
	var moves []game.Move
	queue := slices.Clone(file.nodes[id].Children)
	for len(queue) > 0 && len(moves) < limit {
		id := queue[0]
		queue = queue[1:]
		node := file.nodes[id]
		if node.Move == nil {
			queue = append(queue, node.Children...)
			continue
		}
		if coord := t.coord(node.Move.Coordinate); coord != "" {
			moves = append(moves, game.Move{Coordinate: coord, Color: t.color(node.Move.Color)})
		}
	}
	return moves
}
