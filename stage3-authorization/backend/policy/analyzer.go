package policy

import "slices"

// Op is the kind of a move.
type Op uint8

const (
	OpActivate Op = iota
	OpRead
	OpTake
	OpGrant
	OpDeclassify
)

// Move is one player request.
type Move struct {
	Op     Op
	Role   Role // activate: the role; take: from; grant: to
	Right  Right
	Object Object // take/grant: the object; read/declassify: the file
}

func (m Move) String() string {
	switch m.Op {
	case OpActivate:
		return "activate(" + m.Role.String() + ")"
	case OpRead:
		return "read(" + m.Object.String() + ")"
	case OpTake:
		return "take(" + m.Role.String() + ", " + m.Right.String() + ", " + m.Object.String() + ")"
	case OpGrant:
		return "grant(" + m.Role.String() + ", " + m.Right.String() + ", " + m.Object.String() + ")"
	case OpDeclassify:
		return "declassify(" + m.Object.String() + ")"
	}
	return "unknown"
}

// Apply runs the move through the same operation the game uses.
func (m Move) Apply(s *State) Decision {
	switch m.Op {
	case OpActivate:
		return s.Activate(m.Role)
	case OpRead:
		return s.Read(m.Object)
	case OpTake:
		return s.Take(m.Role, m.Right, m.Object)
	case OpGrant:
		return s.Grant(m.Role, m.Right, m.Object)
	case OpDeclassify:
		return s.Declassify(m.Object)
	}
	return invalid()
}

// ChangingMoves lists every move that can change a state. Reads never do.
func ChangingMoves() []Move {
	var out []Move
	for _, r := range Roles() {
		out = append(out, Move{Op: OpActivate, Role: r})
	}
	for _, op := range []Op{OpTake, OpGrant} {
		for _, role := range Roles() {
			for _, right := range Rights() {
				for _, obj := range Objects() {
					if (Cell{role, right, obj}).Valid() {
						out = append(out, Move{op, role, right, obj})
					}
				}
			}
		}
	}
	for _, f := range Files() {
		out = append(out, Move{Op: OpDeclassify, Object: f})
	}
	return out
}

// Closure returns the largest state reachable from s. Rights only grow and
// levels only fall, so applying every allowed take/grant/declassify under every
// assigned role until nothing changes reaches a fixpoint that dominates every
// reachable state.
func Closure(s State) State {
	var moves []Move
	for _, m := range ChangingMoves() {
		if m.Op != OpActivate {
			moves = append(moves, m)
		}
	}
	for {
		before := s
		for _, role := range AssignedRoles() {
			s.Activate(role)
			for _, m := range moves {
				m.Apply(&s)
			}
		}
		s.Active = before.Active
		if s == before {
			return s
		}
	}
}

// Leaks reports whether F4 can ever be read starting from s.
func Leaks(s State) bool {
	end := Closure(s)
	for _, role := range AssignedRoles() {
		end.Activate(role)
		if end.Read(F4).Allowed {
			return true
		}
	}
	return false
}

// ShortestPath returns a shortest list of moves from start that ends with an
// allowed read of target. It is a breadth-first search over deduplicated states.
func ShortestPath(start State, target Object) ([]Move, bool) {
	read := Move{Op: OpRead, Object: target}
	if probe := start; read.Apply(&probe).Allowed {
		return []Move{read}, true
	}

	type node struct {
		state  State
		parent int32
		move   uint16
	}
	moves := ChangingMoves()
	nodes := []node{{state: start, parent: -1}}
	seen := map[State]struct{}{start: {}}

	for head := 0; head < len(nodes); head++ {
		cur := nodes[head].state
		for i, m := range moves {
			next := cur
			if !m.Apply(&next).Allowed || next == cur {
				continue
			}
			if _, ok := seen[next]; ok {
				continue
			}
			seen[next] = struct{}{}
			nodes = append(nodes, node{state: next, parent: int32(head), move: uint16(i)})

			if probe := next; read.Apply(&probe).Allowed {
				path := []Move{read}
				for n := len(nodes) - 1; nodes[n].parent >= 0; n = int(nodes[n].parent) {
					path = append(path, moves[nodes[n].move])
				}
				slices.Reverse(path)
				return path, true
			}
		}
	}
	return nil, false
}
