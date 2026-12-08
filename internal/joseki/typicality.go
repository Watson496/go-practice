package joseki

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go-practice/internal/game"

	"go-practice/internal/coordinate"
	"go-practice/internal/sgf"
)

type distributionFile struct {
	Version  int                  `json:"version"`
	Branches []distributionBranch `json:"branches"`
}

type distributionBranch struct {
	SGF        string   `json:"sgf"`
	Game       int      `json:"game,omitempty"`
	Node       *int     `json:"node,omitempty"`
	Prefix     []string `json:"prefix,omitempty"`
	Candidates []struct {
		Moves []string `json:"moves"`
		Share int      `json:"share_bps"`
	} `json:"candidates"`
}

type share struct {
	group int
	bps   int
	kind  int
	count int
}

func decodeDistribution(data []byte) (distributionFile, error) {
	var file distributionFile
	err := json.Unmarshal(data, &file)
	if err == nil && (file.Version != 1 || file.Branches == nil) {
		err = fmt.Errorf("配分JSONのversionは1とし、branchesを指定してください")
	}
	return file, err
}

func attachDistribution(file *source, data distributionFile, nextGroup *int) error {
	type transition struct {
		state int
		move  string
	}
	transitions := make(map[transition]int)
	branchStates := make([]int, len(data.Branches))
	for i, branch := range data.Branches {
		state := 0
		for _, move := range branch.Prefix {
			key := transition{state, move}
			if transitions[key] == 0 {
				transitions[key] = len(transitions) + 1
			}
			state = transitions[key]
		}
		branchStates[i] = state
	}
	nodesByState := make(map[int][]int)
	stateByNode := make([]int, len(file.nodes))
	for i, node := range file.nodes {
		state := 0
		if node.Parent >= 0 {
			state = stateByNode[node.Parent]
		}
		if state >= 0 && node.Move != nil {
			move := "pass"
			if point, ok := coordinate.Point(node.Move.Coordinate, node.BoardSize); ok {
				move = string([]byte{byte('a' + point%node.BoardSize), byte('a' + point/node.BoardSize)})
			}
			state = transitions[transition{state, move}]
			if state == 0 {
				state = -1
			}
		}
		stateByNode[i] = state
		if state >= 0 {
			nodesByState[state] = append(nodesByState[state], i)
		}
	}
	file.shares = make(map[int]share)
	for branchIndex, branch := range data.Branches {
		if branch.SGF != file.name && branch.SGF != "" {
			return fmt.Errorf("配分JSONのSGF名が一致しません: %s", branch.SGF)
		}
		var parent *sgf.ReferenceNode
		children := make(map[int][]int)
		matches := nodesByState[branchStates[branchIndex]]
		if branch.Node != nil {
			if *branch.Node < 0 || *branch.Node >= len(file.nodes) || len(branch.Prefix) != 0 && stateByNode[*branch.Node] != branchStates[branchIndex] {
				return fmt.Errorf("配分JSONの局面番号が資料にありません: %d", *branch.Node)
			}
			matches = []int{*branch.Node}
		}
		for _, i := range matches {
			node := &file.nodes[i]
			if branch.Game != 0 && node.Game != branch.Game || branch.Game == 0 && branch.Node == nil && len(branch.Prefix) == 0 && len(node.Setup) != 0 {
				continue
			}
			if parent != nil && (parent.Board != node.Board || parent.Turn != node.Turn || parent.BoardSize != node.BoardSize) {
				return fmt.Errorf("配分JSONの局面を一つに特定できません: %v", branch.Prefix)
			}
			parent = node
			for _, child := range parent.Children {
				node := file.nodes[child]
				if node.Move != nil {
					if point, ok := coordinate.Point(node.Move.Coordinate, node.BoardSize); ok {
						children[point] = append(children[point], child)
					}
				}
			}
		}
		if parent == nil {
			return fmt.Errorf("配分JSONの局面が資料にありません: %v", branch.Prefix)
		}
		total := 0
		*nextGroup = *nextGroup + 1
		for group, candidate := range branch.Candidates {
			if candidate.Share <= 0 || candidate.Share > 10000 || len(candidate.Moves) == 0 {
				return fmt.Errorf("配分JSONの候補群には正の配分と着手が必要です")
			}
			total += candidate.Share
			for _, move := range candidate.Moves {
				x, y, valid := coordinate.ParseSGFPoint(move)
				matches, found := children[y*parent.BoardSize+x]
				if !valid || x >= parent.BoardSize || y >= parent.BoardSize || !found || file.shares[matches[0]].bps != 0 {
					return fmt.Errorf("配分JSONの候補手が存在しないか重複しています: %s", move)
				}
				for _, child := range matches {
					file.shares[child] = share{*nextGroup, candidate.Share, group, 1}
				}
			}
		}
		if total != 10000 {
			return fmt.Errorf("配分JSONの局面ごとの合計は10000にしてください")
		}
	}
	return nil
}

// TypicalMove は目標配分の成分と、その成分内での相対重みを表す。
type TypicalMove struct {
	Coordinate string
	Group      string
	Weight     float64
}

// PlayMatch は局面に照合した資料の推薦、減点、および典型性を表す。
type PlayMatch struct {
	Votes      map[string]int
	Typicality []TypicalMove
	// Corners は局所照合した着点と隅の交点番号を対応づける。全盤照合では nil とする。
	Corners map[string]int
}

type ratio struct {
	from, to               string
	numerator, denominator int
}

func makeRatio(a, b string, left, right share) ratio {
	n, d := left.bps*right.count, right.bps*left.count
	if a > b {
		a, b, n, d = b, a, d, n
	}
	x, y := n, d
	for y != 0 {
		x, y = y, x%y
	}
	return ratio{a, b, n / x, d / x}
}

const typicalityCacheLimit = 512

func (catalog *Catalog) prepareTypicality() {
	catalog.typicalityCache = make(map[string][]TypicalMove)
	seen := make(map[int]bool)
	// 大きな外部資料を登録したときは、起動時の全資料照合の回数を抑える。
	limit := min(typicalityCacheLimit, 100_000/max(1, len(catalog.play)))
	for _, entry := range catalog.play {
		if entry.share.bps == 0 || seen[entry.share.group] {
			continue
		}
		if len(seen) == limit {
			break
		}
		seen[entry.share.group] = true
		stones := make(map[string]string, len(entry.occupied))
		for _, point := range entry.occupied {
			stones[coordinate.FromPoint(point, entry.size)] = string(entry.stones[point])
		}
		catalog.MatchPlay(game.Snapshot{BoardSize: entry.size, CurrentPlayer: string(entry.turn), Stones: stones})
	}
}

func (catalog *Catalog) resolveTypicality(ratios map[ratio]struct{}) []TypicalMove {
	if len(ratios) == 0 {
		return nil
	}
	edges := make([]ratio, 0, len(ratios))
	for e := range ratios {
		edges = append(edges, e)
	}
	slices.SortFunc(edges, func(a, b ratio) int {
		if a.from != b.from {
			return strings.Compare(a.from, b.from)
		}
		if a.to != b.to {
			return strings.Compare(a.to, b.to)
		}
		if a.numerator != b.numerator {
			return a.numerator - b.numerator
		}
		return a.denominator - b.denominator
	})
	var key strings.Builder
	for _, edge := range edges {
		key.WriteString(edge.from)
		key.WriteByte(',')
		key.WriteString(edge.to)
		key.WriteByte(',')
		key.WriteString(strconv.Itoa(edge.numerator))
		key.WriteByte('/')
		key.WriteString(strconv.Itoa(edge.denominator))
		key.WriteByte(';')
	}
	signature := key.String()
	catalog.typicalityMu.Lock()
	defer catalog.typicalityMu.Unlock()
	if result, ok := catalog.typicalityCache[signature]; ok {
		return slices.Clone(result)
	}
	result := solveRatios(edges)
	if catalog.typicalityCache == nil {
		catalog.typicalityCache = make(map[string][]TypicalMove)
	}
	if len(catalog.typicalityCache) < typicalityCacheLimit {
		catalog.typicalityCache[signature] = slices.Clone(result)
	}
	return result
}

// solveRatios は連結成分ごとの対数比を最小二乗で求める。
func solveRatios(edges []ratio) []TypicalMove {
	neighbors := make(map[string][]string)
	for _, e := range edges {
		neighbors[e.from] = append(neighbors[e.from], e.to)
		neighbors[e.to] = append(neighbors[e.to], e.from)
	}
	var result []TypicalMove
	for start := range neighbors {
		component := []string{start}
		for i := 0; i < len(component); i++ {
			move := component[i]
			next := neighbors[move]
			delete(neighbors, move)
			for _, other := range next {
				if !slices.Contains(component, other) {
					component = append(component, other)
				}
			}
		}
		slices.Sort(component)
		n := len(component) - 1
		index := make(map[string]int, len(component))
		for i, move := range component {
			index[move] = i
		}
		matrix := make([][]float64, n)
		for i := range matrix {
			matrix[i] = make([]float64, n+1)
		}
		for _, e := range edges {
			i, ok := index[e.from]
			if !ok {
				continue
			}
			j := index[e.to]
			logRatio := math.Log(float64(e.numerator) / float64(e.denominator))
			if i < n {
				matrix[i][i]++
				matrix[i][n] += logRatio
			}
			if j < n {
				matrix[j][j]++
				matrix[j][n] -= logRatio
			}
			if i < n && j < n {
				matrix[i][j]--
				matrix[j][i]--
			}
		}
		// 最後の候補の対数重みを0に固定して正定値の方程式を解く。
		u := make([]float64, n+1)
		for i := range n {
			for j := i + 1; j < n; j++ {
				factor := matrix[j][i] / matrix[i][i]
				for k := i + 1; k <= n; k++ {
					matrix[j][k] -= factor * matrix[i][k]
				}
			}
		}
		for i := n - 1; i >= 0; i-- {
			u[i] = matrix[i][n]
			for j := i + 1; j < n; j++ {
				u[i] -= matrix[i][j] * u[j]
			}
			u[i] /= matrix[i][i]
		}
		peak := slices.Max(u)
		for i, move := range component {
			result = append(result, TypicalMove{Coordinate: move, Group: component[0], Weight: math.Exp(u[i] - peak)})
		}
	}
	return result
}

// ValidateDistribution は外部資料に対応する配分JSONを検証する。
func (catalog *Catalog) ValidateDistribution(fileIndex int, data []byte) (json.RawMessage, error) {
	if fileIndex < 0 || fileIndex >= len(catalog.files) {
		return nil, ErrReferenceNotFound
	}
	if len(data) > maximumConfigBytes {
		return nil, errConfigTooLarge
	}
	distribution, err := decodeDistribution(data)
	if err != nil {
		return nil, err
	}
	file := catalog.files[fileIndex]
	nextGroup := 0
	if err := attachDistribution(&file, distribution, &nextGroup); err != nil {
		return nil, err
	}
	return json.Marshal(distribution)
}
