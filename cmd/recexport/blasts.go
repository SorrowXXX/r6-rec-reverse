package main

import (
	"strconv"
	"strings"
)

// Blasts (H-1665): the effects of explosive gadgets, named by their effect id.
// Each id was checked on 270 Y11S1 and Y11S3 rounds: the operator of a gadget
// of his own is in every round where its effect appears, and the holes made
// there (hits.csv) have the cause of that gadget. "destroys" is what the gadget
// breaks in the game (soft: soft walls, floors and hatches; hard: reinforced
// walls and hatches too; gadgets: gadgets behind a wall); it is game knowledge,
// not read in the file.
type blastGadget struct {
	name, destroys, operator string // operator: "" for a general gadget
}

var blastGadgets = map[uint64]blastGadget{
	755139546:    {"Frag Grenade", "soft", ""},
	39930571910:  {"Impact Grenade", "soft", ""},
	2439242220:   {"Breach Charge", "soft", ""},
	285380329407: {"Hard Breach Charge", "hard", ""},
	13159102487:  {"Nitro Cell", "soft", ""},
	1412993321:   {"Nitro Cell", "soft", ""},
	39930571368:  {"Claymore", "soft", ""},
	266057087243: {"S.E.L.M.A. Aqua Breacher", "hard", "ACE"},
	44338907834:  {"X-KAIROS", "hard", "HIBANA"},
	428213181853: {"Exothermic Charge", "hard", "THERMITE"},
	9472304510:   {"Cluster Charge", "soft", "FUZE"},
	6798395880:   {"Breaching Round", "soft", "ASH"},
	228342131206: {"LV Explosive Lance", "gadgets", "KALI"},
	71127325879:  {"KS79 Lifeline", "soft", "ZOFIA"},
	240681674602: {"Mag-NET System", "soft", ""}, // the player is the thrower of the projectile
	350341387339: {"RCE-Ratero Charge", "soft", "FLORES"},
	364332895068: {"Volcán Canister", "soft", "GOYO"},
}

// blasts writes blasts.csv: t, effect, gadget, destroys, player, how the player
// is found (operator: the only player of the round with the operator of a
// gadget of his own; object: for a general gadget, the owner of the object
// that leaves the world there, read in the file), x, y, z, surface (most
// common surface of the hits less than 3 m and 0 to 1 s after) and hits (their
// labels). For an operator's gadget the object is not used: a gadget of the
// other side that the blast destroys can leave the world there too.
func (b *builder) blasts() {
	fx := b.worldRows["effects.csv"]
	if len(fx) == 0 {
		return
	}
	var objs []sourceObject
	byOp := map[string][]string{}
	side := map[string]string{}
	for _, p := range b.players {
		byOp[p.operator] = append(byOp[p.operator], p.label)
		side[p.label] = p.side
	}
	hits := b.worldRows["hits.csv"]
	for _, r := range fx {
		id, err := strconv.ParseUint(r[3], 10, 64)
		g, ok := blastGadgets[id]
		if err != nil || !ok || r[5] == "" {
			continue
		}
		if objs == nil {
			objs = b.sourceObjects()
		}
		t, p := fnum(r[0]), rowVec(r, 5)
		who, by := "", ""
		_, owner := nearestSource(objs, t, p)
		switch l := byOp[g.operator]; {
		case g.operator != "" && len(l) == 1:
			who, by = l[0], "operator"
		case g.operator != "":
		case g.name == "Mag-NET System":
			// The blast of a projectile it caught: the attacker who threw it.
			if side[owner] == "attack" {
				who, by = owner, "object"
			}
		case owner != "":
			who, by = owner, "object"
		}
		count := map[string]int{}
		var near []string
		for _, h := range hits {
			if d := fnum(h[1]) - t; d < 0 || d > 1 || rowVec(h, 2).dist(p) >= 3 {
				continue
			}
			count[h[8]]++
			near = append(near, h[0])
		}
		surface, most := "", 0
		for _, s := range []string{"wall", "floor"} {
			if count[s] > most {
				surface, most = s, count[s]
			}
		}
		b.table("blasts.csv", append(append([]string{r[0], r[2], g.name, g.destroys, who, by}, r[5:8]...), surface, strings.Join(near, " ")))
	}
	if len(b.worldRows["blasts.csv"]) > 0 {
		b.info.Confidence["blasts"] = deduced
	}
}
