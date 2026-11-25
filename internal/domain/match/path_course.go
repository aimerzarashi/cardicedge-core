package match

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
)

// 分かれ道から止まるマスまでの道のり 1 つ（core#203・core#204）
type PathRoute struct {
	// 選ぶ行き先の並び（ChoosePathCommand の Path。最初が PathChoices の 1 つ）
	Path []board.Position
	// 入るマス（入る順。最初の行き先から止まるマスまで。最後が止まるマス）
	Positions []board.Position
}

// 止まるマスと通るマスで狭めたコース（core#204）
type PathCourse struct {
	// 残りの道が通るマス（止まるマスは含めない。Position.Compare の順）
	Tiles []board.Position
	// 残りの道の数
	Count int
	// 残りが 1 つのときはその道。2 つ以上で、通るマスでは狭められない（どの道も同じマスを通る）ときは残りのすべての道。ほかは空
	Routes []PathRoute
}

// 止まれるマス（Position.Compare の順）。分かれ道で選ぶ段階のときだけ中身がある
func (m Match) PathStops() ([]board.Position, error) {
	graph, err := m.pathGraph()
	if err != nil || graph == nil {
		return nil, err
	}
	var stops []board.Position
	for _, node := range graph.nodes {
		for _, edge := range node.edges {
			if edge.next < 0 {
				stops = append(stops, edge.stop)
			}
		}
	}
	slices.SortFunc(stops, board.Position.Compare)
	return slices.Compact(stops), nil
}

// stop に止まり、through のマスをすべて（順は問わない）通る道で狭めたコース。止まれないマス・通れないマスを渡すと Count が 0。
// 道を 1 つずつ数え上げず、分かれ道の状態ごとの図の上で数える（格子のような盤面では、12 歩で止まるマス 1 つへの道が数千になり、
// 道を並べて返すと重いため。2026-11-24 オーナー。core#204）
func (m Match) PathCourse(stop board.Position, through []board.Position) (PathCourse, error) {
	graph, err := m.pathGraph()
	if err != nil || graph == nil {
		return PathCourse{Tiles: []board.Position{}, Routes: []PathRoute{}}, err
	}
	var required []board.Position
	for _, position := range through {
		if position != stop && !slices.Contains(required, position) {
			required = append(required, position)
		}
	}
	counter := graph.counter(stop, required)
	course := PathCourse{Tiles: counter.tiles(), Count: counter.count(graph.root, 0), Routes: []PathRoute{}}
	if course.Count == 1 || course.Count > 1 && !graph.narrowable(stop, required, course) {
		course.Routes = counter.routes(graph.root, 0)
	}
	return course, nil
}

// 分かれ道の状態ごとに 1 つの節を持つ道の図。同じ状態（マス・来たマス・残りの歩数・チェックポイントの印・魔力等）からの先は同じなので、
// 1 回だけ作る
type pathGraph struct {
	root  int
	nodes []pathNode
}

type pathNode struct {
	edges []pathEdge
}

// 分かれ道で 1 つ選んで、次の分かれ道か止まるマスまで進んだ分
type pathEdge struct {
	to        board.Position
	positions []board.Position
	// 次の分かれ道の節。止まったら -1
	next int
	stop board.Position
}

// 行き先を選ぶコマンドを今の状態に当てて作る（止まるまでの決まり（行き先が 1 つの間は進む・転送円・拠点・勝ち）を Decide の 1 か所に置き、
// 画面にも NPC にも書き写さないため。2026-11-22 オーナー「止まるマスにエフェクトがかかっている方が良い」。game#127）。行き先を選んでも
// 乱数は引かないが、Decide が乱数の元を求めるので、決まった並びのものを渡す
func (m Match) pathGraph() (*pathGraph, error) {
	index, ok := m.CurrentParticipant()
	if !ok || m.Phase != PhaseChoosingPath {
		return nil, nil
	}
	graph := &pathGraph{}
	seen := map[string]int{}
	root, err := graph.add(m, index, seen)
	if err != nil {
		return nil, err
	}
	graph.root = root
	return graph, nil
}

func (g *pathGraph) add(m Match, index ParticipantIndex, seen map[string]int) (int, error) {
	key, err := m.MovingStateKey(index)
	if err != nil {
		return 0, err
	}
	if id, ok := seen[key]; ok {
		return id, nil
	}
	id := len(g.nodes)
	seen[key] = id
	g.nodes = append(g.nodes, pathNode{})
	var edges []pathEdge
	for _, to := range m.PathChoices() {
		events, err := Decide(m, &ChoosePathCommand{By: index, Path: []board.Position{to}}, time.Time{}, rand.New(rand.NewPCG(0, 0)))
		if err != nil {
			return 0, err
		}
		edge := pathEdge{to: to, positions: []board.Position{}, next: -1}
		var state State = m
		for _, event := range events {
			if state, err = Evolve(state, event); err != nil {
				return 0, err
			}
			if moved, ok := event.(*PieceMovedEvent); ok && moved.Participant == index {
				edge.positions = append(edge.positions, moved.To)
			}
		}
		if len(edge.positions) == 0 {
			return 0, fmt.Errorf("match: choosing path %v moved nothing", to)
		}
		edge.stop = edge.positions[len(edge.positions)-1]
		if after, ok := state.(Match); ok && after.Phase == PhaseChoosingPath {
			// 次の分かれ道に着いたら、そこから先をつなぐ（歩数は 1 歩以上ずつ減るので終わる）
			if edge.next, err = g.add(after, index, seen); err != nil {
				return 0, err
			}
		}
		edges = append(edges, edge)
	}
	g.nodes[id].edges = edges
	return id, nil
}

// 歩く間に変わりうる、その参加者の状態の鍵（位置・来たマス・魔力・チェックポイントの印・周回・手札等と残りの歩数）。参加者の決まった
// 情報（デッキのカードの性能等）は歩いても変わらないので入れない（入れると鍵を作るたびにデッキをまるごと書き出し、格子の盤で道の図と
// NPC の先読みの時間の 4 分の 1 を使っていた。2026-11-25 オーナー。core#207）
func (m Match) MovingStateKey(index ParticipantIndex) (string, error) {
	participant := m.Participants[index]
	participant.Participant = Participant{}
	key, err := json.Marshal(struct {
		Participant    ParticipantState
		RemainingSteps int
	}{participant, m.RemainingSteps})
	return string(key), err
}

// stop に止まり required をすべて通る道を数える。memo は（節・それまでに通った required の印）ごと
type pathCounter struct {
	graph    *pathGraph
	stop     board.Position
	required []board.Position
	full     uint64
	memo     map[[2]uint64]int
}

func (g *pathGraph) counter(stop board.Position, required []board.Position) *pathCounter {
	return &pathCounter{graph: g, stop: stop, required: required, full: 1<<len(required) - 1, memo: map[[2]uint64]int{}}
}

func (c *pathCounter) mark(mask uint64, positions []board.Position) uint64 {
	for _, position := range positions {
		if i := slices.Index(c.required, position); i >= 0 {
			mask |= 1 << i
		}
	}
	return mask
}

// 節から先で、条件に合う道の数
func (c *pathCounter) count(node int, mask uint64) int {
	key := [2]uint64{uint64(node), mask}
	if count, ok := c.memo[key]; ok {
		return count
	}
	total := 0
	for _, edge := range c.graph.nodes[node].edges {
		total += c.countEdge(edge, mask)
	}
	c.memo[key] = total
	return total
}

func (c *pathCounter) countEdge(edge pathEdge, mask uint64) int {
	mask = c.mark(mask, edge.positions)
	if edge.next >= 0 {
		return c.count(edge.next, mask)
	}
	if edge.stop == c.stop && mask == c.full {
		return 1
	}
	return 0
}

// 条件に合う道が通るマス（止まるマスは除く）
func (c *pathCounter) tiles() []board.Position {
	tiles := []board.Position{}
	visited := map[[2]uint64]bool{}
	var visit func(node int, mask uint64)
	visit = func(node int, mask uint64) {
		key := [2]uint64{uint64(node), mask}
		if visited[key] {
			return
		}
		visited[key] = true
		for _, edge := range c.graph.nodes[node].edges {
			if c.countEdge(edge, mask) == 0 {
				continue
			}
			for _, position := range edge.positions {
				if position != c.stop && !slices.Contains(tiles, position) {
					tiles = append(tiles, position)
				}
			}
			if edge.next >= 0 {
				visit(edge.next, c.mark(mask, edge.positions))
			}
		}
	}
	visit(c.graph.root, 0)
	slices.SortFunc(tiles, board.Position.Compare)
	return tiles
}

// 条件に合う道をすべて並べる（残りが少ないときだけ呼ぶ）
func (c *pathCounter) routes(node int, mask uint64) []PathRoute {
	var routes []PathRoute
	for _, edge := range c.graph.nodes[node].edges {
		if c.countEdge(edge, mask) == 0 {
			continue
		}
		if edge.next < 0 {
			routes = append(routes, PathRoute{Path: []board.Position{edge.to}, Positions: slices.Clone(edge.positions)})
			continue
		}
		for _, rest := range c.routes(edge.next, c.mark(mask, edge.positions)) {
			routes = append(routes, PathRoute{
				Path:      append([]board.Position{edge.to}, rest.Path...),
				Positions: append(slices.Clone(edge.positions), rest.Positions...),
			})
		}
	}
	return routes
}

// 光っているマスのどれかを押すと、残りの道が減るか（減らないなら、どの道も同じマスを通っていて、マスでは狭められない）
func (g *pathGraph) narrowable(stop board.Position, required []board.Position, course PathCourse) bool {
	for _, tile := range course.Tiles {
		if slices.Contains(required, tile) {
			continue
		}
		counter := g.counter(stop, append(slices.Clone(required), tile))
		if counter.count(g.root, 0) < course.Count {
			return true
		}
	}
	return false
}
