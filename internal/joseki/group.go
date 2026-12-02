package joseki

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"go-practice/internal/game"
)

type Citation struct {
	Reference          Reference `json:"reference"`
	Source             string    `json:"source"`
	SourceBoardSize    int       `json:"sourceBoardSize"`
	Scope              string    `json:"scope,omitempty"`
	Name               string    `json:"name,omitempty"`
	Preview            string    `json:"preview,omitempty"`
	MatchedSourceNodes []int     `json:"matchedSource,omitempty"`
}

func (hit Hit) citation() Citation {
	return Citation{hit.Reference, hit.Source, hit.SourceBoardSize, hit.Scope, hit.Name, hit.Preview, hit.MatchedSourceNodes}
}

type variationKey struct {
	file, node int
	transform  transform
}

type variationDigests map[variationKey][sha256.Size]byte

func (cache variationDigests) digest(ctx context.Context, catalog *Catalog, key variationKey) ([sha256.Size]byte, error) {
	if err := ctx.Err(); err != nil {
		return [sha256.Size]byte{}, err
	}
	if value, ok := cache[key]; ok {
		return value, nil
	}
	node := catalog.files[key.file].nodes[key.node]
	t := key.transform
	data := struct {
		Setup map[string]string
		Move  game.Move
		Turn  string
	}{Turn: t.color(node.Turn)}
	for coord, color := range node.Setup {
		mapped := t.coord(coord)
		if mapped == "" {
			mapped = "SGF:" + coord
		}
		if data.Setup == nil {
			data.Setup = make(map[string]string)
		}
		data.Setup[mapped] = t.color(color)
	}
	if node.Move != nil {
		mapped := t.coord(node.Move.Coordinate)
		if mapped == "" {
			mapped = "SGF:" + node.Move.Coordinate
		}
		data.Move = game.Move{Color: t.color(node.Move.Color), Coordinate: mapped}
	}
	payload, _ := json.Marshal(data)
	children, err := cache.childDigests(ctx, catalog, key)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	for _, child := range children {
		payload = append(payload, child...)
	}
	value := sha256.Sum256(payload)
	cache[key] = value
	return value, nil
}

func (cache variationDigests) childDigests(ctx context.Context, catalog *Catalog, key variationKey) ([]string, error) {
	var children []string
	for _, child := range catalog.files[key.file].nodes[key.node].Children {
		childKey := key
		childKey.node = child
		digest, err := cache.digest(ctx, catalog, childKey)
		if err != nil {
			return nil, err
		}
		children = append(children, string(digest[:]))
	}
	slices.Sort(children)
	return slices.Compact(children), ctx.Err()
}

func (catalog *Catalog) groupHits(ctx context.Context, hits []Hit) ([]Hit, error) {
	cache := make(variationDigests)
	indices := make(map[string]int)
	type sourcePosition struct{ group, file, node int }
	seenSources := make(map[sourcePosition]bool)
	grouped := hits[:0]
	for _, hit := range hits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ref := hit.Reference
		node := catalog.files[ref.File].nodes[ref.Node]
		t := referenceTransform(ref, node.BoardSize)
		var key strings.Builder
		key.Write(t.stones(node.Board))
		key.WriteString(t.color(node.Turn))
		for _, index := range hit.MatchedMoveIndices {
			key.WriteString(strconv.Itoa(index))
			key.WriteByte(',')
		}
		key.WriteByte(':')
		variation := variationKey{file: ref.File, node: ref.Node, transform: t}
		children, err := cache.childDigests(ctx, catalog, variation)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			key.WriteString(child)
		}
		index, groupedAlready := indices[key.String()]
		if !groupedAlready {
			index = len(grouped)
			indices[key.String()] = index
			grouped = append(grouped, hit)
		}
		position := sourcePosition{group: index, file: ref.File, node: ref.Node}
		if groupedAlready && !seenSources[position] {
			grouped[index].OtherSources = append(grouped[index].OtherSources, hit.citation())
		}
		seenSources[position] = true
	}
	return grouped, nil
}
