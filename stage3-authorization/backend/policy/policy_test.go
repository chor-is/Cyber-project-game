package policy

import "testing"

// with returns the initial state adjusted by the given changes.
func with(changes ...func(*State)) State {
	s := InitialState()
	for _, change := range changes {
		change(&s)
	}
	return s
}

func active(r Role) func(*State) { return func(s *State) { s.Active = r } }

func has(r Role, right Right, o Object) func(*State) {
	return func(s *State) { s.Rights.Add(Cell{r, right, o}) }
}

func file(f Object, level Level, last Role) func(*State) {
	return func(s *State) { s.SetFile(f, FileState{level, last}) }
}

func TestEveryRule(t *testing.T) {
	activate := func(r Role) Move { return Move{Op: OpActivate, Role: r} }
	read := func(f Object) Move { return Move{Op: OpRead, Object: f} }
	take := func(from Role, r Right, o Object) Move { return Move{OpTake, from, r, o} }
	grant := func(to Role, r Right, o Object) Move { return Move{OpGrant, to, r, o} }
	declassify := func(f Object) Move { return Move{Op: OpDeclassify, Object: f} }

	cases := []struct {
		name  string
		state State
		move  Move
		rule  string
	}{
		{"activate assigned", with(), activate(Courier), RuleAllow},
		{"activate back", with(active(Courier)), activate(Visitor), RuleAllow},
		{"activate auditor", with(), activate(Auditor), RuleRoleNotAssigned},
		{"activate keeper", with(), activate(Keeper), RuleRoleNotAssigned},
		{"activate unknown", with(), activate(RoleNone), RuleInvalidInput},
		{"activate out of range", with(), activate(Role(99)), RuleInvalidInput},

		{"read allowed", with(), read(F1), RuleAllow},
		{"read at clearance", with(), read(F2), RuleAllow},
		{"read without r", with(), read(F3), RuleMatrixNoRight},
		{"read above clearance", with(active(Courier)), read(F5), RuleMLSNoReadUp},
		{"read unknown", with(), read(ObjectNone), RuleInvalidInput},
		{"read a role", with(), read(ObjKeeper), RuleInvalidInput},
		{"read with unassigned role", with(active(Keeper)), read(F1), RuleRoleNotAssigned},
		{"read with no role", with(active(RoleNone)), read(F1), RuleRoleNotAssigned},

		{"take allowed", with(active(Courier)), take(Auditor, Declassify, F4), RuleAllow},
		{"take without t", with(), take(Auditor, Declassify, F4), RuleMatrixNoRight},
		{"take t on wrong role", with(active(Courier)), take(Keeper, Read, F4), RuleMatrixNoRight},
		{"take what source lacks", with(active(Courier)), take(Auditor, Read, F4), RuleSourceNoRight},
		{"take r on a role", with(active(Courier)), take(Auditor, Read, ObjKeeper), RuleInvalidInput},
		{"take t on a file", with(active(Courier)), take(Auditor, Take, F4), RuleInvalidInput},
		{"take from nobody", with(active(Courier)), take(RoleNone, Read, F1), RuleInvalidInput},
		{"take no right", with(active(Courier)), take(Auditor, RightNone, F1), RuleInvalidInput},
		{"take with unassigned role", with(active(Auditor)), take(Keeper, Read, F4), RuleRoleNotAssigned},

		{"grant allowed", with(active(Courier)), grant(Visitor, Read, F5), RuleAllow},
		{"grant without g", with(), grant(Courier, Read, F1), RuleMatrixNoRight},
		{"grant g on wrong role", with(active(Courier)), grant(Keeper, Read, F5), RuleMatrixNoRight},
		{"grant what holder lacks", with(active(Courier)), grant(Visitor, Read, F4), RuleSourceNoRight},
		{"grant d on a role", with(active(Courier)), grant(Visitor, Declassify, ObjAuditor), RuleInvalidInput},
		{"grant g on a file", with(active(Courier)), grant(Visitor, Grant, F1), RuleInvalidInput},
		{"grant with unassigned role", with(active(Keeper)), grant(Visitor, Read, F1), RuleRoleNotAssigned},

		{"declassify allowed", with(active(Courier), has(Courier, Declassify, F4)), declassify(F4), RuleAllow},
		{"declassify without d", with(active(Courier)), declassify(F4), RuleMatrixNoRight},
		{"declassify twice by one role", with(active(Courier), has(Courier, Declassify, F4), file(F4, Secret, Courier)), declassify(F4), RuleFourEyes},
		{"declassify by second role", with(has(Visitor, Declassify, F4), file(F4, Secret, Courier)), declassify(F4), RuleAllow},
		{"declassify at floor", with(active(Courier), has(Courier, Declassify, F1)), declassify(F1), RuleLevelFloor},
		{"declassify unknown", with(active(Courier)), declassify(ObjectNone), RuleInvalidInput},
		{"declassify with unassigned role", with(active(Auditor)), declassify(F4), RuleRoleNotAssigned},
		{"declassify person rule", with(has(Visitor, Declassify, F4), file(F4, Secret, Courier), func(s *State) { s.FourEyesPerson = true }), declassify(F4), RuleFourEyes},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := c.state
			after := c.state
			d := c.move.Apply(&after)
			if d.Rule != c.rule || d.Allowed != (c.rule == RuleAllow) {
				t.Fatalf("%s: got %s allowed=%v, want %s", c.move, d.Rule, d.Allowed, c.rule)
			}
			if d.Reason == "" {
				t.Error("decision has no reason")
			}
			if !d.Allowed && after != before {
				t.Error("a denied move changed the state")
			}
		})
	}
}

func TestOperationEffects(t *testing.T) {
	s := with(active(Courier))
	s.Take(Auditor, Declassify, F4)
	if !s.Rights.Has(Cell{Courier, Declassify, F4}) || !s.Rights.Has(Cell{Auditor, Declassify, F4}) {
		t.Error("take must copy the right to the active role and keep the source")
	}
	s.Grant(Visitor, Declassify, F4)
	if !s.Rights.Has(Cell{Visitor, Declassify, F4}) {
		t.Error("grant must add to the target role")
	}
	s.Declassify(F4)
	if got, _ := s.File(F4); got != (FileState{Secret, Courier}) {
		t.Errorf("declassify: got %+v", got)
	}
}

func TestInitialStateDoesNotLeakDirectly(t *testing.T) {
	for _, role := range AssignedRoles() {
		s := with(active(role))
		if d := s.Read(F4); d.Allowed {
			t.Errorf("%s can read F4 at the start", role)
		}
		if d := s.Declassify(F4); d.Allowed {
			t.Errorf("%s can declassify F4 at the start", role)
		}
	}
}

func TestSingleConditionIsNotEnough(t *testing.T) {
	// r without a low enough level.
	s := with(active(Courier), has(Courier, Read, F4))
	if d := s.Read(F4); d.Rule != RuleMLSNoReadUp {
		t.Errorf("r alone: %s", d.Rule)
	}
	// Low level without r.
	s = with(active(Courier), file(F4, Internal, Visitor))
	if d := s.Read(F4); d.Rule != RuleMatrixNoRight {
		t.Errorf("level alone: %s", d.Rule)
	}
	// One declassification leaves SECRET.
	s = with(active(Courier), has(Courier, Read, F4), has(Courier, Declassify, F4))
	s.Declassify(F4)
	if d := s.Read(F4); d.Rule != RuleMLSNoReadUp {
		t.Errorf("one declassify: %s", d.Rule)
	}
	if d := s.Declassify(F4); d.Rule != RuleFourEyes {
		t.Errorf("second declassify by the same role: %s", d.Rule)
	}
}

func replay(t *testing.T, moves []Move) State {
	t.Helper()
	s := InitialState()
	for i, m := range moves {
		if d := m.Apply(&s); !d.Allowed {
			t.Fatalf("move %d %s denied: %s", i+1, m, d.Rule)
		}
	}
	return s
}

func TestShortestPathIsTenMoves(t *testing.T) {
	path, ok := ShortestPath(InitialState(), F4)
	if !ok {
		t.Fatal("stage is not solvable")
	}
	replay(t, path)
	if len(path) != 10 {
		t.Fatalf("shortest path has %d moves, want 10: %v", len(path), path)
	}
	if last := path[len(path)-1]; last.Op != OpRead || last.Object != F4 {
		t.Fatalf("path does not end by reading F4: %v", path)
	}
}

// An independent depth-first search, not sharing code with ShortestPath, shows
// that no sequence of 9 moves or fewer reads F4.
func TestNoShorterPath(t *testing.T) {
	moves := ChangingMoves()
	best := map[State]int{} // most moves still available when a state was visited
	var search func(s State, left int) bool
	search = func(s State, left int) bool {
		// The read itself is one move.
		if probe := s; left >= 1 && probe.Read(F4).Allowed {
			return true
		}
		if left <= 1 || best[s] >= left {
			return false
		}
		best[s] = left
		for _, m := range moves {
			next := s
			if m.Apply(&next).Allowed && next != s && search(next, left-1) {
				return true
			}
		}
		return false
	}
	if search(InitialState(), 9) {
		t.Fatal("F4 can be read in 9 moves or fewer")
	}
}

func TestWarmUpPath(t *testing.T) {
	replay(t, []Move{
		{Op: OpActivate, Role: Courier},
		{OpTake, Auditor, Declassify, F3},
		{OpTake, Auditor, Read, F3},
		{Op: OpDeclassify, Object: F3},
		{Op: OpRead, Object: F3},
	})
}

func TestIntendedSolution(t *testing.T) {
	s := replay(t, []Move{
		{Op: OpActivate, Role: Courier},
		{OpTake, Auditor, Take, ObjKeeper},
		{OpTake, Keeper, Read, F4},
		{OpTake, Auditor, Declassify, F4},
		{Op: OpDeclassify, Object: F4},
		{OpGrant, Visitor, Declassify, F4},
		{Op: OpActivate, Role: Visitor},
		{Op: OpDeclassify, Object: F4},
		{Op: OpActivate, Role: Courier},
		{Op: OpRead, Object: F4},
	})
	if got, _ := s.File(F4); got.Level != Internal {
		t.Errorf("F4 level = %s", got.Level)
	}
}

func TestLeaks(t *testing.T) {
	if !Leaks(InitialState()) {
		t.Error("the shipped table must leak")
	}
	if Leaks(with(func(s *State) { s.FourEyesPerson = true })) {
		t.Error("four-eyes by person must block the flag")
	}
	for _, c := range []Cell{
		{Courier, Take, ObjAuditor},
		{Courier, Grant, ObjVisitor},
		{Auditor, Declassify, F4},
		{Auditor, Take, ObjKeeper},
		{Keeper, Read, F4},
	} {
		if Leaks(with(func(s *State) { s.Rights.Remove(c) })) {
			t.Errorf("removing %s should block the flag", c)
		}
	}
}

// The closure argument must agree with the search: a patched table where the
// closure says "no leak" has no path either.
func TestLeaksAgreesWithSearch(t *testing.T) {
	for _, c := range InitialRights() {
		s := with(func(s *State) { s.Rights.Remove(c) })
		_, found := ShortestPath(s, F4)
		if found != Leaks(s) {
			t.Errorf("without %s: search=%v closure=%v", c, found, Leaks(s))
		}
	}
}
