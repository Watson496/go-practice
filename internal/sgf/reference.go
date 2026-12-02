package sgf

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
)

const maximumReferenceMiB = 8
const MaximumReferenceBytes = maximumReferenceMiB << 20
const maximumReferenceNodes = 200_000

// ReferenceNode はSGFの資料内の局面を保持する。親と子の番号は同じ資料内に限る。
type ReferenceNode struct {
	Parent     int
	Game       int
	Children   []int
	BoardSize  int
	Board      string
	Turn       string
	Move       *game.Move
	Setup      map[string]string
	Name       string
	Comment    string
	Labels     map[string]string
	MarkValues map[string][]string
	Properties []game.SGFProperty
}

// DecodeReference は大きな棋譜集合を、アプリの対局として保存せずに読み込む。
func DecodeReference(data []byte) ([]ReferenceNode, error) {
	if len(data) > MaximumReferenceBytes {
		return nil, &inputSizeLimitError{kind: inputByteLimit, cause: fmt.Errorf("資料は%d MiB以下のUTF-8のSGFを指定してください", maximumReferenceMiB)}
	}
	if !utf8.Valid(data) {
		return nil, decodeErrorf(reasonEncoding, "資料はUTF-8で記述してください")
	}
	contents := string(data)
	collection, err := parseCollection(strings.TrimPrefix(contents, "\uFEFF"), maximumReferenceNodes)
	if err != nil {
		if IsInputSizeLimit(err) {
			return nil, err
		}
		return nil, withDecodeReason(reasonSyntax, err)
	}
	ascii := isASCII(contents)
	var result []ReferenceNode
	for index, root := range collection.games {
		size, err := rootBoardSize(root)
		if err != nil {
			return nil, err
		}
		if _, err := validateGoGameType(root); err != nil {
			return nil, err
		}
		if ca, ok := root.Value("CA"); ok && !strings.EqualFold(ca, "UTF-8") && !ascii {
			return nil, decodeErrorf(reasonCharset, "資料の文字コードCA[%s]には対応していません", ca)
		}
		handicapValue, _ := root.Value("HA")
		handicap, err := strconv.Atoi(handicapValue)
		if err != nil {
			handicap = 0
		}
		turn := initialTurn(root, handicap)
		name, _ := root.Value("GN")
		if name == "" {
			name, _ = root.Value("ON")
		}
		if _, err := addReferenceNode(&result, root, -1, index+1, size, make([]string, size*size), turn, name); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func addReferenceNode(nodes *[]ReferenceNode, current *node, parent, gameNumber, size int, grid []string, turn, name string) (int, error) {
	entry := ReferenceNode{Parent: parent, Game: gameNumber, BoardSize: size, Name: name, Properties: gameProperties(current.Properties)}
	entry.Comment, _ = current.Value("C")
	if comment, ok := current.Value("GC"); ok {
		entry.Comment = strings.TrimSpace(comment + "\n" + entry.Comment)
	}
	// 資料では棋譜全体の情報を置く局面を制限しない。
	if err := validatePropertyList(entry.Properties, true); err != nil {
		return 0, err
	}
	for _, prop := range current.Properties {
		switch prop.Ident {
		case "TR", "SQ", "CR", "MA", "SL":
			for index, value := range prop.Values {
				if !validPointListSeparator(prop, index) {
					continue
				}
				if entry.MarkValues == nil {
					entry.MarkValues = make(map[string][]string)
				}
				entry.MarkValues[prop.Ident] = append(entry.MarkValues[prop.Ident], value)
			}
		}
		if prop.Ident == "LB" {
			for _, label := range prop.ComposeValues {
				if len(label) != 2 {
					continue
				}
				if coord, err := sgfToGTP(label[0], size); err == nil && coord != "pass" {
					if entry.Labels == nil {
						entry.Labels = make(map[string]string)
					}
					entry.Labels[coord] = label[1]
				}
			}
		}
	}
	setup, err := setupStones(current, size)
	if err != nil {
		return 0, err
	}
	entry.Setup = setup
	for coord, color := range setup {
		point, _ := coordinate.Point(coord, size)
		grid[point] = color
	}
	if err := validateNodeMove(current); err != nil {
		return 0, withDecodeReason(reasonMove, err)
	}
	if color, value, ok := nodeMove(current); ok {
		coord, err := sgfToGTP(value, size)
		if err != nil {
			return 0, withDecodeReason(reasonMove, err)
		}
		entry.Move = &game.Move{Color: color, Coordinate: coord}
		if point, ok := coordinate.Point(coord, size); ok {
			game.ApplyDiagramMove(size, grid, point, color)
		}
		turn = game.OtherColor(color)
	}
	if player, ok := current.Value("PL"); ok {
		if !game.IsColor(player) {
			return 0, decodeErrorf(reasonSetup, "手番PL[%s]が不正です", player)
		}
		turn = player
	}
	entry.Turn = turn
	board := make([]byte, len(grid))
	for i, color := range grid {
		if color != "" {
			board[i] = color[0]
		}
	}
	entry.Board = string(board)
	index := len(*nodes)
	*nodes = append(*nodes, entry)
	for i, child := range current.Children {
		childGrid := grid
		if i < len(current.Children)-1 {
			childGrid = slices.Clone(grid)
		}
		id, err := addReferenceNode(nodes, child, index, gameNumber, size, childGrid, turn, name)
		if err != nil {
			return 0, err
		}
		(*nodes)[index].Children = append((*nodes)[index].Children, id)
	}
	return index, nil
}
