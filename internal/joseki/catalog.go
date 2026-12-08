// Package joseki は外部のSGF資料を読み込み、局面・手順・語句で検索する。
package joseki

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go-practice/internal/sgf"
)

const (
	scopeWhole         = "whole"
	maximumConfigMiB   = 1
	maximumConfigBytes = maximumConfigMiB << 20
)

var (
	errConfigTooLarge  = fmt.Errorf("定石資料の設定ファイルは%d MiB以下にしてください", maximumConfigMiB)
	errConfigFormat    = errors.New("定石資料の設定はJSON配列を1つ指定してください")
	errConfigPath      = errors.New("定石資料のpathを指定してください")
	errConfigScope     = errors.New("定石資料のscopeが不正です")
	errConfigGame      = errors.New("定石資料の棋譜番号は1以上を指定してください")
	errConfigGameScope = errors.New("定石資料の棋譜ごとのscopeが不正です")
)

type registration struct {
	Play       bool
	Typicality string
	Path       string
	Scope      string
	Games      map[int]string
}

type source struct {
	name            string
	scope           string
	games           map[int]string
	nodes           []sgf.ReferenceNode
	shares          map[int]share
	playScopePoints map[int][]int
}

type LoadError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Catalog struct {
	files            []source
	play             []playEntry
	nextDistribution int
	typicalityMu     sync.Mutex
	typicalityCache  map[string][]TypicalMove
	Errors           []LoadError
}

func validScope(scope string) bool {
	return scope == "" || scope == "local" || scope == scopeWhole
}

// Load は設定ファイルから資料を読み込む。ファイルごとの読み込みエラーはカタログに残す。
func Load(configPath string) (*Catalog, error) {
	catalog := &Catalog{}
	if err := catalog.addBundledPlay(); err != nil {
		return nil, err
	}
	if configPath == "" {
		catalog.prepareTypicality()
		return catalog, nil
	}
	f, err := os.Open(configPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maximumConfigBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maximumConfigBytes {
		return nil, errConfigTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var registrations []registration
	if err := decoder.Decode(&registrations); err != nil {
		return nil, fmt.Errorf("%w：%w", errConfigFormat, err)
	}
	if registrations == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errConfigFormat
	}
	for _, entry := range registrations {
		if entry.Path == "" {
			return nil, errConfigPath
		}
		if !validScope(entry.Scope) {
			return nil, fmt.Errorf("%w：%q", errConfigScope, entry.Path)
		}
		for game, scope := range entry.Games {
			if game < 1 {
				return nil, fmt.Errorf("%w：%q", errConfigGame, entry.Path)
			}
			if !validScope(scope) {
				return nil, fmt.Errorf("%w：%q", errConfigGameScope, entry.Path)
			}
		}
	}
	for _, entry := range registrations {
		path := entry.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(configPath), path)
		}
		info, err := os.Stat(path)
		switch {
		case err != nil:
			catalog.recordError(path, err)
		case info.IsDir() && entry.Typicality != "":
			catalog.recordError(path, fmt.Errorf("配分JSONはSGFファイル単位で指定してください"))
		case info.IsDir():
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				catalog.recordError(path, err)
				continue
			}
			_ = filepath.WalkDir(resolved, func(file string, d fs.DirEntry, err error) error {
				if err != nil {
					catalog.recordError(file, err)
					return nil
				}
				if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(file), ".sgf") {
					rel, _ := filepath.Rel(resolved, file)
					catalog.add(file, filepath.Join(filepath.Base(path), rel), entry)
				}
				return nil
			})
		case info.Mode().IsRegular():
			if entry.Typicality != "" && !filepath.IsAbs(entry.Typicality) {
				entry.Typicality = filepath.Join(filepath.Dir(configPath), entry.Typicality)
			}
			catalog.add(path, filepath.Base(path), entry)
		default:
			catalog.recordError(path, fmt.Errorf("通常のファイルまたはディレクトリを指定してください"))
		}
	}
	catalog.prepareTypicality()
	return catalog, nil
}

func (catalog *Catalog) recordError(path string, err error) {
	catalog.Errors = append(catalog.Errors, LoadError{Path: path, Message: err.Error()})
}

func (catalog *Catalog) add(path, name string, entry registration) {
	f, err := os.Open(path)
	if err != nil {
		catalog.recordError(path, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, sgf.MaximumReferenceBytes+1))
	if err != nil {
		catalog.recordError(path, err)
		return
	}
	nodes, err := sgf.DecodeReference(data)
	if err != nil {
		catalog.recordError(path, err)
		return
	}
	file := source{name: name, scope: entry.Scope, games: entry.Games, nodes: nodes}
	catalog.files = append(catalog.files, file)
	if entry.Play {
		if entry.Typicality != "" {
			if err := catalog.loadDistribution(&file, entry.Typicality); err != nil {
				catalog.recordError(entry.Typicality, err)
				file.shares = nil
			}
		}
		catalog.addPlay(file)
	}
}

func (file source) scopeFor(node sgf.ReferenceNode) string {
	if scope, ok := file.games[node.Game]; ok {
		return scope
	}
	return file.scope
}

func (catalog *Catalog) loadDistribution(file *source, path string) error {
	input, err := os.Open(path)
	if err != nil {
		return err
	}
	defer input.Close()
	data, err := io.ReadAll(io.LimitReader(input, maximumConfigBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maximumConfigBytes {
		return errConfigTooLarge
	}
	distribution, err := decodeDistribution(data)
	if err != nil {
		return err
	}
	return attachDistribution(file, distribution, &catalog.nextDistribution)
}
