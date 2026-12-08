package joseki

import (
	"embed"
	"fmt"
	"path"
	"strings"

	"go-practice/internal/coordinate"
	"go-practice/internal/game"
	"go-practice/internal/sgf"
)

type playEntry struct {
	size, point int
	corner      *int
	turn        byte
	stones      string
	points      []int
	bad         bool
	share       share
	occupied    []int
}

//go:embed bundled/*.sgf bundled/typicality.json
var bundledPlay embed.FS

func (catalog *Catalog) addBundledPlay() error {
	data, err := bundledPlay.ReadFile("bundled/typicality.json")
	if err != nil {
		return err
	}
	distribution, err := decodeDistribution(data)
	if err != nil {
		return err
	}
	for _, item := range []struct {
		path  string
		scope string
	}{
		{"bundled/19-local.sgf", "local"},
		{"bundled/19-setup-local.sgf", "local"},
		{"bundled/13-local.sgf", "local"},
		{"bundled/5-whole.sgf", scopeWhole},
		{"bundled/6-whole.sgf", scopeWhole},
		{"bundled/7-whole.sgf", scopeWhole},
		{"bundled/9-whole.sgf", scopeWhole},
		{"bundled/13-whole.sgf", scopeWhole},
		{"bundled/19-whole.sgf", scopeWhole},
	} {
		data, err := bundledPlay.ReadFile(item.path)
		if err != nil {
			return err
		}
		nodes, err := sgf.DecodeReference(data)
		if err != nil {
			return fmt.Errorf("同梱定石資料 %s: %w", item.path, err)
		}
		file := source{name: path.Base(item.path), nodes: nodes, scope: item.scope}
		if item.scope != scopeWhole {
			file.playScopePoints, err = bundledScopePoints(nodes)
			if err != nil {
				return fmt.Errorf("同梱定石資料 %s: %w", item.path, err)
			}
		}
		matching := distributionFile{Version: distribution.Version}
		for _, branch := range distribution.Branches {
			if branch.SGF == file.name {
				matching.Branches = append(matching.Branches, branch)
			}
		}
		if len(matching.Branches) > 0 {
			if err := attachDistribution(&file, matching, &catalog.nextDistribution); err != nil {
				return fmt.Errorf("同梱定石資料 %s: %w", item.path, err)
			}
		}
		catalog.addPlay(file)
	}
	return nil
}

// 同梱の局所資料では、開始図の×印を周辺の配石の照合に使う。
func bundledScopePoints(nodes []sgf.ReferenceNode) (map[int][]int, error) {
	byGame := make(map[int][]int)
	for _, node := range nodes {
		if node.Parent >= 0 {
			continue
		}
		for _, mark := range node.MarkValues["MA"] {
			coordinates, err := sgf.ExpandPoints(mark, node.BoardSize)
			if err != nil {
				return nil, err
			}
			for _, coord := range coordinates {
				point, _ := coordinate.Point(coord, node.BoardSize)
				byGame[node.Game] = append(byGame[node.Game], point)
			}
		}
	}
	return byGame, nil
}

func (catalog *Catalog) addPlay(file source) {
	for i, node := range file.nodes {
		if node.Move == nil || node.Parent < 0 || len(node.Setup) > 0 {
			continue
		}
		parent := file.nodes[node.Parent]
		if node.Move.Color != parent.Turn {
			continue
		}
		point, ok := coordinate.Point(node.Move.Coordinate, node.BoardSize)
		if !ok {
			continue
		}
		e := playEntry{size: node.BoardSize, point: point, turn: parent.Turn[0], stones: parent.Board, share: file.shares[i]}
		if e.share.bps > 0 {
			for p := range len(e.stones) {
				if e.stones[p] != 0 {
					e.occupied = append(e.occupied, p)
				}
			}
		}
		for _, property := range node.Properties {
			e.bad = e.bad || property.Ident == "BM" || property.Ident == "DO"
		}
		points, err := moveArea(e, file.scopeFor(node) != scopeWhole)
		if err == nil {
			if file.scopeFor(node) != scopeWhole {
				corner := 0
				if points[0]%e.size != 0 {
					corner += e.size - 1
				}
				if points[0]/e.size != 0 {
					corner += e.size * (e.size - 1)
				}
				e.corner = &corner
			}
			e.points = append(points, file.playScopePoints[node.Game]...)
			catalog.play = append(catalog.play, e)
		}
	}
}

// PlayMoves は着手用資料に一致した手を返す。正は定石手、負は悪手・疑問手。
func (catalog *Catalog) PlayMoves(position game.Snapshot) map[string]int {
	return catalog.MatchPlay(position).Votes
}

// MatchPlay は着手用資料の評価と典型性を返す。
func (catalog *Catalog) MatchPlay(position game.Snapshot) PlayMatch {
	size := position.BoardSize
	grid := make([]byte, size*size)
	for coord, stone := range position.Stones {
		if point, ok := coordinate.Point(coord, size); ok {
			grid[point] = stone[0]
		}
	}
	votes := make(map[string]uint8)
	corners := make(map[string]int)
	wholeBoard := false
	type distributionKey struct {
		group    int
		position string
	}
	shares := make(map[distributionKey]map[string]share)
	for _, e := range catalog.play {
		if e.size != size {
			continue
		}
		for symmetry := range boardSymmetryCount {
			t := transform{source: size, target: size, symmetry: symmetry, flipped: e.turn != position.CurrentPlayer[0]}
			matches := true
			for _, p := range e.points {
				point, _ := t.point(p)
				if grid[point] != t.colorByte(e.stones[p]) {
					matches = false
					break
				}
			}
			if !matches {
				continue
			}
			move, _ := t.point(e.point)
			coord := coordinate.FromPoint(move, size)
			if e.corner == nil {
				wholeBoard = true
			} else {
				corner, _ := t.point(*e.corner)
				previous, ok := corners[coord]
				if !ok || cornerDistance(move, corner, size) < cornerDistance(move, previous, size) ||
					(cornerDistance(move, corner, size) == cornerDistance(move, previous, size) && corner < previous) {
					corners[coord] = corner
				}
			}
			if e.bad {
				votes[coord] |= 2
			} else {
				votes[coord] |= 1
				if e.share.bps > 0 {
					stones := make([]byte, size*size)
					for _, p := range e.occupied {
						target, _ := t.point(p)
						stones[target] = grid[target]
					}
					key := distributionKey{e.share.group, string(stones)}
					if shares[key] == nil {
						shares[key] = make(map[string]share)
					}
					shares[key][coord] = e.share
				}
			}
		}
	}
	result := make(map[string]int)
	for move, vote := range votes {
		switch vote {
		case 1:
			result[move] = 1
		case 2:
			result[move] = -1
		}
	}
	ratios := make(map[ratio]struct{})
	for _, group := range shares {
		counts := make(map[int]int)
		for _, item := range group {
			counts[item.kind]++
		}
		for a, left := range group {
			left.count = counts[left.kind]
			if result[a] != 1 {
				continue
			}
			for b, right := range group {
				right.count = counts[right.kind]
				if a < b && result[b] == 1 {
					ratios[makeRatio(a, b, left, right)] = struct{}{}
				}
			}
		}
	}
	if wholeBoard {
		corners = nil
	}
	return PlayMatch{Votes: result, Typicality: catalog.resolveTypicality(ratios), Corners: corners}
}

func cornerDistance(point, corner, size int) int {
	dx, dy := point%size-corner%size, point/size-corner/size
	return dx*dx + dy*dy
}

func moveArea(e playEntry, local bool) ([]int, error) {
	size := e.size
	x0, x1, y0, y1 := 0, size-1, 0, size-1
	if local {
		x0, x1, y0, y1 = e.point%size, e.point%size, e.point/size, e.point/size
		for p := range len(e.stones) {
			if e.stones[p] == 0 {
				continue
			}
			x, y := p%size, p/size
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
		if strings.Trim(e.stones, "\x00") == "" {
			return nil, fmt.Errorf("空盤の着手からは隅の定石の範囲を決められない")
		}
		// 石と候補を含む矩形を近い隅まで伸ばし、盤内側には2路の余裕を取る。
		if x0+x1 == size-1 || y0+y1 == size-1 {
			return nil, fmt.Errorf("局所資料の隅を特定できない")
		}
		if x0+x1 < size-1 {
			x0, x1 = 0, min(size-1, x1+2)
		} else {
			x0, x1 = max(0, x0-2), size-1
		}
		if y0+y1 < size-1 {
			y0, y1 = 0, min(size-1, y1+2)
		} else {
			y0, y1 = max(0, y0-2), size-1
		}
		if x1-x0+1 > 2*size/3 || y1-y0+1 > 2*size/3 {
			return nil, fmt.Errorf("局所の照合範囲が広すぎる")
		}
	}
	points := make([]int, 0, (x1-x0+1)*(y1-y0+1))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			points = append(points, y*size+x)
		}
	}
	return points, nil
}
