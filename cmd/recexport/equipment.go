package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/csv"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Equipment and weapons (H-1630 to H-1641): the names and slots of the loadout as
// the game shows them, the ammunition at the start, the details of each reload,
// the weapon of each shot, and one row per weapon in hand (weapons.csv) with its
// states (weapon_states.csv).

// gameNames gives the name the game shows for a writing of an object in the
// sources of the export (game_names.csv, H-1641): a name of the public UID list
// that the game does not show ("SHEET CHARGE"), the capitals of the list
// ("BEARING 9"), or another writing of a catalogue ("Mag-NET", "Volcan
// Canister"). The game names are from the official operator and weapon pages.
var gameNames = loadGameNames()

//go:embed game_names.csv
var gameNamesCSV string

func loadGameNames() map[string]string {
	m := map[string]string{}
	rd := csv.NewReader(strings.NewReader(gameNamesCSV))
	rd.Comment = '#'
	rows, err := rd.ReadAll()
	if err != nil {
		panic(err)
	}
	for _, r := range rows[1:] {
		m[r[0]] = r[1]
	}
	return m
}

// gameName returns the name the game shows for n, or n.
func gameName(n string) string {
	if g, ok := gameNames[n]; ok {
		return g
	}
	return n
}

// nameColumns are the columns that name a weapon, a gadget or an item, in every
// table; objects.csv names its objects in "name".
var nameColumns = map[string]bool{
	"weapon": true, "item": true, "gadget": true, "primary_weapon": true, "secondary_weapon": true,
	"primary_gadget": true, "secondary_gadget": true, "gadget_weapon": true,
}

// useGameNames puts the game's name in every cell that names an object, so that
// an object has one name in the whole export, whatever source gave it.
func useGameNames(sheets []sheet) {
	for _, sh := range sheets {
		if len(sh.rows) == 0 {
			continue
		}
		var cols []int
		for i, h := range sh.rows[0] {
			if nameColumns[h] || h == "name" && sh.name == "objects" {
				cols = append(cols, i)
			}
		}
		for _, r := range sh.rows[1:] {
			for _, i := range cols {
				if i < len(r) {
					r[i] = gameName(r[i])
				}
			}
		}
	}
}

// shieldOperators hold their shield in place of a primary weapon: the replay
// has no primary weapon for them, and the shield is their primary gadget
// (H-1641). The game shows the shield as their primary weapon.
var shieldOperators = map[string]bool{"BLITZ": true, "MONTAGNE": true, "CLASH": true}

// riflesInSecondary: the replay keeps Blackbeard's rifle in the secondary weapon
// slot (spawn slot table and HUD) and has no primary weapon; the game shows his
// rifles as primary weapons and gives him no secondary weapon (H-1641).
var riflesInSecondary = map[string]bool{"BLACKBEARD": true}

// playerEquip is what this file adds to a player.
type playerEquip struct {
	swapWeapons             bool        // the secondary weapon slot holds the primary weapon
	start                   [4]startRow // ammunition when the loadout is given, per loadout slot
	gadgetWeapon            uint64      // weapon that fires the ability (H-1639)
	gadgetName, gadgetLevel string
}

type startRow struct {
	set                  bool
	count, reserve, most int
}

// fixLoadout gives the game names and slots of the loadout.
func (p *player) fixLoadout() {
	for i, n := range p.loadoutNames {
		if g, ok := gameNames[n]; ok {
			p.loadoutNames[i] = g
		}
	}
	if p.equip.gadgetWeapon != 0 {
		p.equip.gadgetName, p.equip.gadgetLevel = uidName(p.equip.gadgetWeapon, "Weapon"), levelList
		if g, ok := gameNames[p.equip.gadgetName]; ok {
			p.equip.gadgetName = g
		}
		if p.equip.gadgetName == "" && p.loadoutNames[2] != "" {
			p.equip.gadgetName, p.equip.gadgetLevel = p.loadoutNames[2], "ability"
		}
	}
	if p.loadout[0] != "" {
		return
	}
	switch {
	case riflesInSecondary[p.operator] && p.loadout[1] != "":
		p.loadout[0], p.loadout[1] = p.loadout[1], ""
		p.loadoutNames[0], p.loadoutNames[1] = p.loadoutNames[1], ""
		p.loadoutLevels[0], p.loadoutLevels[1] = p.loadoutLevels[1], ""
		p.equip.swapWeapons = true
	case shieldOperators[p.operator] && p.loadoutNames[2] != "":
		p.loadoutNames[0], p.loadoutLevels[0] = p.loadoutNames[2], p.loadoutLevels[2]
	}
}

// slotName is the slot of the game for a slot of the replay.
func (p *player) slotName(s string) string {
	if p != nil && p.equip.swapWeapons && s == "secondary_weapon" {
		return "primary_weapon"
	}
	return s
}

func slotIndex(s string) int {
	for i, n := range loadoutSlots {
		if n == s {
			return i
		}
	}
	return -1
}

// startHeader are the columns added to players.csv (H-1633).
var startHeader = []string{
	"primary_weapon_magazine", "primary_weapon_loaded", "primary_weapon_reserve",
	"secondary_weapon_magazine", "secondary_weapon_loaded", "secondary_weapon_reserve",
	"primary_gadget_count", "primary_gadget_max", "secondary_gadget_count", "secondary_gadget_max",
	"gadget_weapon_id", "gadget_weapon", "gadget_weapon_level",
}

func (p *playerRow) startCells() []string {
	out := make([]string, 0, len(startHeader))
	cell := func(s startRow, v int) string {
		if !s.set || v < 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	for i := 0; i < 2; i++ {
		s := p.equip.start[i]
		out = append(out, cell(s, s.most), cell(s, s.count), cell(s, s.reserve))
	}
	for i := 2; i < 4; i++ {
		s := p.equip.start[i]
		most := s.most
		if most == gadgetMaxPlaceholder {
			most = -1
		}
		out = append(out, cell(s, s.count), cell(s, most))
	}
	return append(out, contentID(p.equip.gadgetWeapon), p.equip.gadgetName, p.equip.gadgetLevel)
}

// gadgetMaxPlaceholder is the HUD maximum of the gadget slot of some
// operators (Azami, Blackbeard, Blitz, Deimos, Finka, Kali, Lesion, Lion,
// Wamai): not a number of gadgets, so it is not written.
const gadgetMaxPlaceholder = 99

// noteStart keeps the first complete HUD values of each slot: the ammunition
// when the loadout is given.
func (p *player) noteStart(slot string, s format.Stock) {
	i := slotIndex(slot)
	if i < 0 || p.equip.start[i].set || s.Count < 0 || s.Max <= 0 || i < 2 && s.Reserve < 0 {
		return
	}
	p.equip.start[i] = startRow{true, s.Count, s.Reserve, s.Max}
}

// reloadGrace is how long after the end of a reload the HUD count may still
// rise (H-1634).
const reloadGrace = 0.5

// reloadCells are the columns added to reloads.csv: rounds in the weapon before
// and after, magazine size, refilled (after >= magazine), weapon (H-1634).
func (b *builder) reloadCells(p *player, slot string, r format.Reload, stocks []format.Stock) []string {
	t1, _ := b.seconds(r.EndTick)
	before, after, most := -1, -1, -1
	for _, s := range stocks {
		if s.Slot != r.Slot {
			continue
		}
		if s.Tick < r.StartTick {
			before, most = s.Count, s.Max
			continue
		}
		t, ok := b.seconds(s.Tick)
		if !ok || t > t1+reloadGrace {
			break
		}
		if s.Count > after {
			after = s.Count
		}
		if s.Max >= 0 {
			most = s.Max
		}
	}
	if after < 0 {
		after = before
	}
	cell := func(v int) string {
		if v < 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	refilled := ""
	if after >= 0 && most > 0 {
		refilled = strconv.FormatBool(after >= most)
	}
	id, name := "", ""
	if i := slotIndex(slot); i >= 0 && p != nil {
		id, name = p.loadout[i], p.loadoutNames[i]
	}
	return []string{cell(before), cell(after), cell(most), refilled, id, name}
}

// weaponTrack is a weapon in hand during the walk of the entities (H-1632).
type weaponTrack struct {
	label     string // objects.csv
	ref       uint64 // entity reference, never written
	uid       uint64
	holder    *player
	body      uint64 // the body of the holder that has the weapon: Skopós has two
	from      float64
	att       format.WeaponAttachments
	hasAtt    bool
	rounds    int
	intervals map[float32]int
	modes     map[[2]uint32]int // weapon class and fire mode of the holder at the rounds fired
	state     int               // last state written, -1 none
	states    [][]string        // t, code, read before the holder was known
}

// weaponStateNames names the states of the weapon animation block (H-1636).
var weaponStateNames = map[uint32]string{
	0:  "idle",
	4:  "firing",
	12: "drawing",
	13: "putting_away",
}

// reloadStates are the states seen during the HUD reloads (H-1636).
var reloadStates = map[uint32]bool{1: true, 2: true, 3: true, 7: true, 8: true, 9: true, 10: true, 30: true, 31: true}

func stateName(c uint32) string {
	if n, ok := weaponStateNames[c]; ok {
		return n
	}
	if reloadStates[c] {
		return "reloading"
	}
	return ""
}

// holderOf finds the player who holds a weapon: its update carries the pawn
// reference of the player followed by its own reference (H-1632).
func holderOf(pay []byte, ref uint64, byPawn map[uint64]*player) (*player, uint64) {
	var self [8]byte
	binary.LittleEndian.PutUint64(self[:], ref)
	for k := 8; k+8 <= len(pay); {
		i := bytes.Index(pay[k:], self[:])
		if i < 0 {
			return nil, 0
		}
		k += i
		body := binary.LittleEndian.Uint64(pay[k-8:])
		if p := byPawn[body]; p != nil {
			return p, body
		}
		k++
	}
	return nil, 0
}

// weaponUpdate reads one update of a weapon in hand.
func (b *builder) weaponUpdate(w *weaponTrack, t float64, pay []byte, chain []uint32, byPawn map[uint64]*player, mode map[*player][2]uint32) {
	if w.holder == nil {
		w.holder, w.body = holderOf(pay, w.ref, byPawn)
	}
	u, ok := format.DecodeWeaponUpdate(pay, chain)
	if !ok {
		return
	}
	if u.HasState {
		c := u.State
		if c == 5 {
			c = 4 // 4 and 5 alternate shot after shot: one firing state per burst
		}
		if int(c) != w.state {
			w.state = int(c)
			w.states = append(w.states, []string{num(t), strconv.Itoa(int(c))})
		}
	}
	for _, c := range u.Cycles {
		if c.Code != 0 {
			continue
		}
		w.rounds++
		if c.Seconds > 0.01 && c.Seconds < 5 {
			w.intervals[float32(math.Round(float64(c.Seconds)*1000)/1000)]++
		}
		if m, ok := mode[w.holder]; ok && w.holder != nil {
			w.modes[m]++
		}
	}
}

// weaponHeader is the header of weapons.csv: one row per weapon in hand.
var weaponHeader = []string{"weapon_object", "player", "slot", "weapon_id", "weapon", "rounds_fired", "ammo_spent",
	"fire_interval", "rate_of_fire", "weapon_class_id", "fire_mode",
	"sight_id", "sight", "barrel_id", "barrel", "grip_id", "grip", "underbarrel_id", "underbarrel",
	"magazine_id", "magazine"}

// fireModes names the fire mode word of the player block (H-447, H-1637).
var fireModes = map[uint32]string{0: "automatic", 3: "single"}

// weaponTables writes weapons.csv and weapon_states.csv from the weapons in hand.
func (b *builder) weaponTables() {
	falls := b.round.ammoFalls()
	for _, w := range b.weapons {
		if w.holder == nil && w.rounds == 0 {
			continue
		}
		label, slot, id, name := "", "", contentID(w.uid), ""
		if p := w.holder; p != nil {
			label = p.label
			for i, v := range p.loadout {
				if v != "" && v == id {
					slot, name = loadoutSlots[i], p.loadoutNames[i]
					break
				}
			}
			if slot == "" && id != "" && contentID(p.equip.gadgetWeapon) == id {
				slot, name = "gadget_weapon", p.equip.gadgetName
			}
		}
		if name == "" {
			name = uidName(w.uid, "Weapon")
		}
		row := []string{w.label, label, slot, id, name, strconv.Itoa(w.rounds), "", "", "", "", ""}
		if slot == "primary_weapon" || slot == "secondary_weapon" {
			spent := 0
			for _, f := range falls {
				if f.player == label && f.slot == slot && (w.holder.shell == 0 || w.holder.inBody(w.body, f.t)) {
					spent += f.n
				}
			}
			row[6] = strconv.Itoa(spent)
		}
		if iv, n := float32(0), 0; len(w.intervals) > 0 {
			for k, c := range w.intervals {
				if c > n || c == n && k < iv {
					iv, n = k, c
				}
			}
			row[7] = num(roundTo(float64(iv), 1000))
			row[8] = strconv.Itoa(int(math.Round(60 / float64(iv))))
		}
		if len(w.modes) > 0 {
			var best [2]uint32
			n := 0
			for k, c := range w.modes {
				if c > n || c == n && (k[0] < best[0] || k[0] == best[0] && k[1] < best[1]) {
					best, n = k, c
				}
			}
			row[9] = strconv.Itoa(int(best[0]))
			row[10] = fireModes[best[1]]
			if row[10] == "" {
				row[10] = strconv.Itoa(int(best[1]))
			}
		}
		if row[10] != "automatic" {
			// Only a weapon fired in automatic mode gives its rate of fire; for the
			// others fire_interval is the shortest time the game allows between two
			// shots (H-1631).
			row[8] = ""
		}
		a := w.att
		for _, x := range []struct {
			v uint64
			t string
		}{{a.SightUID, "WeaponAttachmentSight"}, {a.BarrelUID, "WeaponAttachmentBarrel"}, {a.GripUID, "WeaponAttachmentGrip"},
			{a.UnderbarrelUID, "WeaponAttachmentUnderbarrel"}, {a.MagazineUID, "WeaponAttachmentMagazine"}} {
			row = append(row, contentID(x.v), uidName(x.v, x.t))
		}
		if a.WeaponSkinUID != 0 || a.AttachmentFinishUID != 0 || a.CharmUID != 0 {
			// The skin, finish and charm of a player's weapons are almost always a
			// combination of his own, kept from match to match: identity.json only.
			b.cosmetics = append(b.cosmetics, weaponCosmetic{w.label, label, id,
				contentID(a.WeaponSkinUID), contentID(a.AttachmentFinishUID), contentID(a.CharmUID)})
		}
		b.table("weapons.csv", row)
		for _, s := range w.states {
			c, _ := strconv.Atoi(s[1])
			b.table("weapon_states.csv", []string{s[0], label, w.label, stateName(uint32(c)), s[1]})
		}
	}
}

// sortWeapons keeps the order of objects.csv.
func sortWeapons(ws []*weaponTrack) {
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].from < ws[j].from })
}

func (b *builder) playerByLabel(l string) *player {
	for _, p := range b.players {
		if p.label == l {
			return p
		}
	}
	return nil
}

// shotCells are the columns added to shots.csv: unit direction, range (from
// the origin to the end point) and the weapon, named from the loadout of the
// player who holds it (H-1635).
func (b *builder) shotCells(w *weaponTrack, uid uint64, who string, ray format.BulletRay) []string {
	d := ray.Dir
	out := []string{num(roundTo(float64(d[0]), 1000)), num(roundTo(float64(d[1]), 1000)), num(roundTo(float64(d[2]), 1000)),
		num(roundTo(float64(ray.DistM), 100))}
	id, name, slot := contentID(uid), "", ""
	var p *player
	if w != nil {
		p = w.holder
	}
	if p == nil {
		p = b.playerByLabel(who)
	}
	if p != nil && id != "" {
		for i := 0; i < 2; i++ {
			if p.loadout[i] == id {
				slot, name = loadoutSlots[i], p.loadoutNames[i]
			}
		}
	}
	if name == "" {
		name = uidName(uid, "Weapon")
	}
	return append(out, id, name, slot)
}

// Columns of shots.csv.
const shotWeaponID, shotWeapon, shotSlot = 13, 14, 15

// rifleGadgets are the gadgets mounted under the main weapon: the game logs their
// shots on that weapon.
var rifleGadgets = map[string]bool{"Skeleton Key": true, "Airjab Launcher": true}

// rifleGadgetShots gives the shots of a gadget mounted under the main weapon to
// the gadget: the count of the gadget falls just after the shot, and the count of
// the weapon does not (H-1914).
func (b *builder) rifleGadgetShots() {
	for _, p := range b.players {
		if !rifleGadgets[p.loadoutNames[2]] {
			continue
		}
		var shots [][]string
		for _, r := range b.worldRows["shots.csv"] {
			if r[1] == p.label && r[shotSlot] == "primary_weapon" {
				shots = append(shots, r)
			}
		}
		last := -1
		for _, x := range b.worldRows["inventory.csv"] { // t, player, slot, count
			if x[1] != p.label || x[2] != "primary_gadget" {
				continue
			}
			n, err := strconv.Atoi(x[3])
			if err != nil {
				continue
			}
			t := fnum(x[0])
			for fall := last - n; fall > 0; fall-- {
				// The last shot before the fall that is still the weapon's.
				for i := len(shots) - 1; i >= 0; i-- {
					r := shots[i]
					if s := fnum(r[0]); s <= t+0.01 && s >= t-shotToCount && r[shotSlot] == "primary_weapon" {
						r[shotWeaponID], r[shotWeapon], r[shotSlot] = p.loadout[2], p.loadoutNames[2], "primary_gadget"
						break
					}
				}
			}
			last = n
		}
	}
}

// abilityItems names item ids of the player block that format.ItemNames does
// not name (H-1640): each id is used by one operator only, that operator uses
// no other unnamed id, and the name is the operator's ability. Found on one set
// of Y11S3 rounds and checked on another one (same operator for every use).
var abilityItems = map[uint32]string{
	106: "Remote Gas Grenade",     // Smoke
	131: "Trax Stingers",          // Gridlock
	135: "F-NATT Dread Mine",      // Fenrir
	222: "Evil Eye",               // Maestro
	228: "Surya Gate",             // Aruni
	302: "Yokai",                  // Echo
	303: "RCE-Ratero Charge",      // Flores
	304: "Kludge Drone",           // Brava
	400: "Breaching Hammer",       // Sledge
	501: "Cardiac Sensor",         // Pulse
	503: "Flip Sight",             // Glaz
	505: "Le Roc Shield",          // Montagne
	517: "Adrenal Surge",          // Finka
	522: "CCE Shield MK2",         // Clash
	531: "Remah Dash",             // Oryx
	555: "Spec-IO Electro-Sensor", // Solis
	563: "Zoto Canister",          // Tubarão
}
