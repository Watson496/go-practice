package game

// ApplyDiagramMove はSGFの参考図に着手を適用する。コウや手番による対局中の制約は適用しない。
func ApplyDiagramMove(size int, grid []string, point int, color string) {
	grid[point] = color
	captureAdjacentOpponents(size, grid, point, color)
	stones, liberties := groupOnBoard(size, grid, point)
	if len(liberties) == 0 {
		for _, stone := range stones {
			grid[stone] = ""
		}
	}
}

func captureAdjacentOpponents(size int, grid []string, point int, color string) []int {
	opponent := OtherColor(color)
	var captured []int
	checked := make(map[int]bool)
	for _, neighbor := range pointNeighbors(size, point) {
		if grid[neighbor] != opponent || checked[neighbor] {
			continue
		}
		stones, liberties := groupOnBoard(size, grid, neighbor)
		for _, stone := range stones {
			checked[stone] = true
		}
		if len(liberties) == 0 {
			captured = append(captured, stones...)
			for _, stone := range stones {
				grid[stone] = ""
			}
		}
	}
	return captured
}
