package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// identityFile is the only file that can hold names, account ids or dates. It is
// written only with -with-identity. Without it, a folder is anonymous: delete
// this file to share the rest.
const identityFile = "identity.json"

type identity struct {
	Warning   string           `json:"warning"`
	MatchID   string           `json:"match_id"`
	DateTime  string           `json:"datetime"`
	TeamNames [2]string        `json:"team_names"`
	Recorder  recorder         `json:"recorded_by"`
	Players   []identityPlayer `json:"players"`
	// WeaponCosmetics are the skin, attachment finish and charm of each weapon
	// in hand (H-1638): a player's combination is almost always his own and
	// stays the same from match to match, so it is not in the CSV files.
	WeaponCosmetics []weaponCosmetic `json:"weapon_cosmetics"`
}

// weaponCosmetic is the look of one weapon of weapons.csv.
type weaponCosmetic struct {
	WeaponObject     string `json:"weapon_object"`
	Player           string `json:"player"`
	WeaponID         string `json:"weapon_id"`
	SkinID           string `json:"skin_id"`
	AttachmentSkinID string `json:"attachment_skin_id"`
	CharmID          string `json:"charm_id"`
}

// Ids are strings: they do not fit in the numbers of JavaScript.
type recorder struct {
	Player    string `json:"player"` // "" = not a player of the round (spectator)
	AccountID string `json:"account_id"`
	ProfileID string `json:"profile_id"`
}

type identityPlayer struct {
	Player    string `json:"player"`
	Name      string `json:"name"`
	AccountID string `json:"account_id"`
	ProfileID string `json:"profile_id"`
}

func (b *builder) identity() *identity {
	h := b.r.Header
	id := &identity{
		Warning:   "Personal data. Do not share this file without the agreement of the players.",
		MatchID:   h.Get("id"),
		DateTime:  h.Get("datetime"),
		TeamNames: [2]string{h.Get("teamname0"), h.Get("teamname1")},
		Recorder:  recorder{AccountID: h.Get("recordingplayerid"), ProfileID: h.Get("recordingprofileid")},
		Players:   []identityPlayer{},

		WeaponCosmetics: append([]weaponCosmetic{}, b.cosmetics...),
	}
	if a, err := strconv.ParseUint(id.Recorder.AccountID, 10, 64); err == nil && a != 0 {
		id.Recorder.Player = b.labelOf(a)
	}
	for _, p := range b.players {
		ip := identityPlayer{Player: p.label, Name: p.name, ProfileID: p.profile}
		if p.account != 0 {
			ip.AccountID = strconv.FormatUint(p.account, 10)
		}
		if !p.inHeader { // only the HUD has a name; keep it if there is one
			n := 0
			for name, accounts := range b.names {
				if name != "" && accounts[p.account] {
					ip.Name = name
					n++
				}
			}
			if n > 1 {
				ip.Name = ""
			}
		}
		id.Players = append(id.Players, ip)
	}
	return id
}

func writeIdentity(dir string, id *identity) error {
	js, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, identityFile), append(js, '\n'), 0o600)
}
