package joseki

import (
	"errors"
	"fmt"
	"slices"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/sgf"
)

const detailPositionLimit = 16

var errInvalidSymmetry = errors.New("資料の対称変換が不正です")

type Diagram struct {
	Node       int                          `json:"node"`
	Parent     int                          `json:"parent"`
	Children   []int                        `json:"children,omitempty"`
	Turn       string                       `json:"turn"`
	Move       *game.Move                   `json:"move,omitempty"`
	Setup      map[string]string            `json:"setup,omitempty"`
	Labels     map[string]string            `json:"labels,omitempty"`
	Marks      map[string]map[string]string `json:"marks,omitempty"`
	Comment    string                       `json:"comment,omitempty"`
	Properties []game.SGFProperty           `json:"properties,omitempty"`
	FitsBoard  bool                         `json:"fitsBoard"`
}

type Difference struct {
	Coordinate string `json:"coordinate"`
	Source     string `json:"source"`
	Actual     string `json:"actual"`
}

type Detail struct {
	ActualTurn string `json:"actualTurn,omitempty"`
	Hit
	Stones         map[string]string `json:"stones"`
	Before         []Diagram         `json:"before"`
	Position       Diagram           `json:"position"`
	ChildPositions []Diagram         `json:"after"`
	Compared       []string          `json:"compared,omitempty"`
	Differences    []Difference      `json:"differences,omitempty"`
}

// BoardComparison は資料と比較する盤面、手番、および交点を指定する。
type BoardComparison struct {
	BoardSize int
	Stones    map[string]string
	Turn      string
	Region    []string
}

func (position BoardComparison) validateRegion() ([]int, error) {
	if !game.IsSupportedBoardSize(position.BoardSize) {
		return nil, fmt.Errorf("対応する盤サイズを指定してください")
	}
	return region(position.Region, position.BoardSize)
}

func (position BoardComparison) validate() ([]byte, []int, error) {
	points, err := position.validateRegion()
	if err != nil {
		return nil, nil, err
	}
	if !game.IsColor(position.Turn) {
		return nil, nil, fmt.Errorf("盤面には手番を指定してください")
	}
	board := make([]byte, position.BoardSize*position.BoardSize)
	for coord, color := range position.Stones {
		point, ok := coordinate.Point(coord, position.BoardSize)
		if !ok || !game.IsColor(color) {
			return nil, nil, fmt.Errorf("石の配置%qが不正です", coord)
		}
		board[point] = color[0]
	}
	return board, points, nil
}

// ErrReferenceNotFound は指定された資料や資料内の局面が存在しないことを示す。
var ErrReferenceNotFound = errors.New("資料または資料内の局面が見つかりません")

func (catalog *Catalog) Detail(ref Reference, comparison *BoardComparison, childOffset int) (Detail, error) {
	if ref.File < 0 || ref.Node < 0 || !game.IsSupportedBoardSize(ref.BoardSize) {
		return Detail{}, fmt.Errorf("資料内の局面または座標変換が不正です")
	}
	if ref.Symmetry < 0 || ref.Symmetry >= boardSymmetryCount {
		return Detail{}, errInvalidSymmetry
	}
	if ref.File >= len(catalog.files) {
		return Detail{}, ErrReferenceNotFound
	}
	file := catalog.files[ref.File]
	if ref.Node >= len(file.nodes) {
		return Detail{}, ErrReferenceNotFound
	}
	size := file.nodes[ref.Node].BoardSize
	t := referenceTransform(ref, size)
	if !t.hasValidOffsets() {
		return Detail{}, fmt.Errorf("資料の座標変換が不正です")
	}
	if childOffset < 0 {
		return Detail{}, fmt.Errorf("子局面の開始位置が不正です")
	}
	result := Detail{Hit: catalog.hit(ref.File, ref.Node, t), Stones: make(map[string]string), Before: []Diagram{}, ChildPositions: []Diagram{}}
	position := file.nodes[ref.Node]
	projected := t.stones(position.Board)
	for point, color := range projected {
		if color != 0 {
			result.Stones[coordinate.FromPoint(point, t.target)] = string(color)
		}
	}
	result.Position = diagram(file, ref.Node, t)
	for id := position.Parent; id >= 0 && len(result.Before) < detailPositionLimit; id = file.nodes[id].Parent {
		result.Before = append(result.Before, diagram(file, id, t))
	}
	slices.Reverse(result.Before)
	if childOffset < len(position.Children) {
		for _, id := range position.Children[childOffset:min(childOffset+detailPositionLimit, len(position.Children))] {
			result.ChildPositions = append(result.ChildPositions, diagram(file, id, t))
		}
	}
	if comparison == nil {
		return result, nil
	}
	if comparison.BoardSize != ref.BoardSize {
		return Detail{}, fmt.Errorf("比較には資料の変換先と同じ盤サイズの局面を指定してください")
	}
	result.ActualTurn = comparison.Turn
	board, points, err := comparison.validate()
	if err != nil {
		return Detail{}, err
	}
	if !comparisonRegionAllowed(size, ref.BoardSize, points) {
		return Detail{}, fmt.Errorf("盤サイズが異なる比較には範囲を指定してください")
	}
	points = comparisonPoints(points, t.target)
	if !t.containsRegion(points) {
		return Detail{}, fmt.Errorf("比較範囲が資料の盤外にあります")
	}
	for _, p := range points {
		c := coordinate.FromPoint(p, t.target)
		result.Compared = append(result.Compared, c)
		if board[p] != projected[p] {
			result.Differences = append(result.Differences, Difference{Coordinate: c, Source: stoneColor(projected[p]), Actual: stoneColor(board[p])})
		}
	}
	return result, nil
}

func stoneColor(color byte) string {
	if color == 0 {
		return ""
	}
	return string(color)
}

func diagram(file source, id int, t transform) Diagram {
	node := file.nodes[id]
	result := Diagram{Node: id, Parent: node.Parent, Children: node.Children, Turn: t.color(node.Turn), Comment: node.Comment, Properties: node.Properties, FitsBoard: true}
	if node.Move != nil {
		mapped := t.coord(node.Move.Coordinate)
		result.Move = &game.Move{Coordinate: mapped, Color: t.color(node.Move.Color)}
		result.FitsBoard = mapped != ""
	}
	for point, color := range node.Setup {
		if mapped := t.coord(point); mapped != "" {
			if result.Setup == nil {
				result.Setup = make(map[string]string)
			}
			result.Setup[mapped] = t.color(color)
		} else {
			result.FitsBoard = false
		}
	}
	for point, label := range node.Labels {
		if mapped := t.coord(point); mapped != "" {
			if result.Labels == nil {
				result.Labels = make(map[string]string)
			}
			result.Labels[mapped] = label
		}
	}
	for ident, values := range node.MarkValues {
		for _, value := range values {
			points, err := sgf.ExpandPoints(value, t.source)
			if err != nil {
				continue
			}
			for _, point := range points {
				mapped := t.coord(point)
				if mapped == "" {
					continue
				}
				if result.Marks == nil {
					result.Marks = make(map[string]map[string]string)
				}
				if result.Marks[ident] == nil {
					result.Marks[ident] = make(map[string]string)
				}
				result.Marks[ident][mapped] = ident
			}
		}
	}
	return result
}
