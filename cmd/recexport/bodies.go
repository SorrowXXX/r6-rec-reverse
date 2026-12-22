package main

import (
	"math"
	"sort"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Skopós has two bodies, and the player plays one at a time. The second one is an
// entity of the player class with the same character as the player's pawn (H-1623).
// The file only writes the body that is played: the other one stays silent. So the
// body that has updates is the one the player is in (H-1937).

// bodySpan says that the player is in the body ref from t to the next span.
type bodySpan struct {
	t   float64
	ref uint64
}

// bodyRun is the fewest updates in a row that make a change of body. The body left
// alone writes one or two updates at the start of the round.
const bodyRun = 5

// findBodies fills player.shell and player.bodies for Skopós. With two of them in
// the round, nothing says whose body it is: they are left as they are.
func (b *builder) findBodies() {
	var p *player
	for _, q := range b.players {
		if !strings.HasPrefix(q.operator, "SKOP") || q.pawn == 0 {
			continue
		}
		if p != nil {
			return
		}
		p = q
	}
	if p == nil {
		return
	}
	pawns := map[uint64]bool{}
	for _, q := range b.players {
		pawns[q.pawn] = true
	}
	character := uint64(0)
	other := map[uint64]uint64{} // body that is no pawn -> its character
	for _, s := range format.EntitySpawns(b.r.Data, b.f) {
		if s.Ref == p.pawn {
			character = s.ArchetypeUID
		} else if s.Class == format.ClassPlayerHash && !pawns[s.Ref] {
			other[s.Ref] = s.ArchetypeUID
		}
	}
	shell := uint64(0)
	for ref, c := range other {
		if c != character {
			continue
		}
		if shell != 0 {
			return
		}
		shell = ref
	}
	if shell == 0 || character == 0 {
		return
	}
	var seen []bodySpan
	for _, s := range format.PlayerSamples(b.r.Data, b.f, map[uint64]bool{p.pawn: true, shell: true}) {
		if s.Tick < 0 {
			continue
		}
		if t, ok := b.seconds(s.Tick); ok {
			seen = append(seen, bodySpan{t, s.Pawn})
		}
	}
	p.shell, p.bodies = shell, bodySpans(seen, p.pawn)
}

// bodySpans joins the updates of the two bodies of a player, in order of time, into
// the times when he is in each. first is his body if nothing says otherwise.
func bodySpans(seen []bodySpan, first uint64) []bodySpan {
	out := []bodySpan{{math.Inf(-1), first}}
	for i := 0; i < len(seen); {
		j := i
		for j < len(seen) && seen[j].ref == seen[i].ref {
			j++
		}
		if j-i >= bodyRun && seen[i].ref != out[len(out)-1].ref {
			out = append(out, seen[i])
		}
		i = j
	}
	if len(out) > 1 && len(seen) > 0 {
		// The first body played counts from the start of the round.
		n := 0
		for _, s := range seen {
			if s.t < out[1].t && s.ref == first {
				n++
			}
		}
		if n < bodyRun {
			out = out[1:]
			out[0].t = math.Inf(-1)
		}
	}
	return out
}

// inBody tells if the player is in the body ref at t. A player with one body
// always is.
func (p *player) inBody(ref uint64, t float64) bool {
	if p.shell == 0 {
		return ref == p.pawn
	}
	i := sort.Search(len(p.bodies), func(i int) bool { return p.bodies[i].t > t })
	return i > 0 && p.bodies[i-1].ref == ref
}

// byBody gives the player of each body: the pawns, and Skopós's second body.
func (b *builder) byBody() map[uint64]*player {
	m := map[uint64]*player{}
	for _, p := range b.players {
		if p.pawn != 0 {
			m[p.pawn] = p
		}
	}
	for _, p := range b.players {
		if p.shell != 0 {
			m[p.shell] = p
		}
	}
	return m
}

// bodyLabel is the player who is in the body ref at t, "" if none is.
func bodyLabel(bodies map[uint64]*player, ref uint64, t float64) string {
	if p := bodies[ref]; p != nil && p.inBody(ref, t) {
		return p.label
	}
	return ""
}
