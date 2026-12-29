// Command analyze proves what the stage 3 policy table allows.
package main

import (
	"fmt"
	"time"

	"cpectf/stage3/policy"
)

func main() {
	fmt.Println("== Shortest path to read F4 (BFS over the game operations) ==")
	began := time.Now()
	path, ok := policy.ShortestPath(policy.InitialState(), policy.F4)
	if !ok {
		fmt.Println("NO PATH: F4 cannot be read")
	} else {
		s := policy.InitialState()
		for i, m := range path {
			active := s.Active
			d := m.Apply(&s)
			fmt.Printf("%2d. [%-7s] %-28s %s\n", i+1, active, m, d.Rule)
		}
		fmt.Printf("length: %d moves (searched in %s)\n", len(path), time.Since(began).Round(time.Millisecond))
	}

	fmt.Println()
	fmt.Println("== Remove one right from the initial matrix (role four-eyes, as shipped) ==")
	report(false)
	fmt.Println()
	fmt.Println("== Patch: four-eyes checks the person, then remove one right ==")
	report(true)
}

func report(person bool) {
	base := policy.InitialState()
	base.FourEyesPerson = person
	fmt.Printf("%-26s %s\n", "(nothing removed)", verdict(policy.Leaks(base)))
	for _, c := range policy.InitialRights() {
		s := base
		s.Rights.Remove(c)
		fmt.Printf("%-26s %s\n", "- "+c.String(), verdict(policy.Leaks(s)))
	}
}

func verdict(leaks bool) string {
	if leaks {
		return "still leaks"
	}
	return "BLOCKED  <- candidate fix"
}
