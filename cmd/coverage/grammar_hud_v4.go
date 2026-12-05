package main

import "github.com/SorrowXXX/r6-rec-reverse/format"

// gHud reads a HUDChannel payload: the operation lists of Y7S1 onward
// (gOps), else the object tree of Dissect V4 (format.ParseHudSnapshotV4 for
// the registry row, HudStateV4.Apply for the timed records, H-569). The tree
// is stateful: a record reads only against the tree left by the records
// before it, so under -shuffle the snapshot fails and nothing after it reads.
func (s *scanner) gHud(c *cur, region string) {
	sp := c.save()
	s.gOps(c, region)
	if !c.bad && c.p == c.e {
		return
	}
	c.restore(sp)
	if c.e <= c.p || c.b[c.p] != 4 {
		c.bad = true
		return
	}
	base := c.p
	body := c.b[c.p:c.e]
	mark := func(a, z int, k format.HudSpanKindV4) {
		if l := hudLevelV4(k); l > levelFramed {
			c.o.spans = append(c.o.spans, span{base + a, base + z, l})
		}
	}
	if region == "prelude" {
		st, err := format.ParseHudSnapshotV4(body, mark)
		if err != nil {
			c.bad = true
			return
		}
		s.hudV4 = st
	} else {
		if s.hudV4 == nil || s.hudV4.Apply(body, mark) != nil {
			c.bad = true
			return
		}
	}
	c.p = c.e
}

// hudLevelV4: walk structure (masks, tags, counts, lengths, classes) is
// checked by reading every record of the round to its last byte against the
// tree (structLevel, H-452 rule); ids and strings are probable; fixed-width
// values stay framed.
func hudLevelV4(k format.HudSpanKindV4) level {
	switch k {
	case format.HudSpanStruct, format.HudSpanClass:
		return structLevel
	case format.HudSpanID, format.HudSpanString:
		return levelProbable
	}
	return levelFramed
}
