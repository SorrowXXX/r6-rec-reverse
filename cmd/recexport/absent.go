package main

import "strconv"

// Players in the round but not in the file header (substitutes?) have no
// operator, team or side in the file. They are deduced: the operator from the
// primary gadget (an ability is carried by one operator only, H-1512), the side
// from the operator, and the team from the header players of that side.

// operatorSides is the side of each operator, as the file headers give it: 76
// operators in 436 rounds (Y11S1 and Y11S3), never on both sides.
var operatorSides = map[string]string{}

func init() {
	for side, ops := range map[string][]string{
		"attack": {"ACE", "AMARU", "ASH", "BLACKBEARD", "BLITZ", "BRAVA", "BUCK", "CAPITÃO", "DEIMOS", "DOKKAEBI",
			"FINKA", "FLORES", "FUZE", "GLAZ", "GRIDLOCK", "GRIM", "HIBANA", "IANA", "IQ", "KALI", "LION", "MAVERICK",
			"MONTAGNE", "NOMAD", "NØKK", "RAM", "RAUORA", "SENS", "SLEDGE", "SOLID SNAKE", "STRIKER", "THATCHER",
			"THERMITE", "TWITCH", "YING", "ZERO", "ZOFIA"},
		"defense": {"ALIBI", "ARUNI", "AZAMI", "BANDIT", "CASTLE", "CAVEIRA", "CLASH", "DENARI", "DOC", "ECHO", "ELA",
			"FENRIR", "FROST", "GOYO", "JÄGER", "KAID", "KAPKAN", "LESION", "MAESTRO", "MELUSI", "MIRA", "MOZZIE",
			"MUTE", "NOOR", "ORYX", "PULSE", "ROOK", "SENTRY", "SKOPÓS", "SMOKE", "SOLIS", "TACHANKA", "THORN",
			"THUNDERBIRD", "TUBARÃO", "VALKYRIE", "VIGIL", "WAMAI", "WARDEN"},
	} {
		for _, op := range ops {
			operatorSides[op] = side
		}
	}
}

// operatorOfAbility is the operator whose ability is the primary gadget id, or
// "" when it is not known.
func operatorOfAbility(uid uint64) string {
	loadoutNamesOnce.Do(loadLoadoutNames)
	op := ""
	for _, n := range loadoutNames[strconv.FormatUint(uid, 10)+"/primary_gadget"] {
		if op != "" && n.operator != op {
			return ""
		}
		op = n.operator
	}
	return op
}

// absentPlayers fills the team and side of the players not in the file header
// whose operator was deduced from the loadout (see objects).
func (b *builder) absentPlayers() {
	teamOf := map[string]string{}
	for _, p := range b.players {
		if p.inHeader && p.side != "" && p.team != "" {
			if t, ok := teamOf[p.side]; ok && t != p.team {
				teamOf[p.side] = "?"
			} else {
				teamOf[p.side] = p.team
			}
		}
	}
	n := 0
	for _, p := range b.players {
		if p.inHeader || p.operator == "" {
			continue
		}
		side := operatorSides[p.operator]
		if side == "" {
			continue
		}
		p.side = side
		if t := teamOf[side]; t != "?" {
			p.team = t
		}
		n++
	}
	if n > 0 {
		b.info.Confidence["players.not_in_header"] = deduced
		b.warn("%d players not in the file header: operator, team and side deduced from the loadout", n)
	}
}
