package format

import "testing"

func TestItemNames(t *testing.T) {
	ops := map[string]bool{}
	for _, n := range Operators {
		ops[n] = true
	}
	gadgets := map[string]bool{}
	for _, g := range GadgetArchetypes {
		gadgets[g.Name] = true
	}
	for id, it := range ItemNames {
		if it.Operator != "" && !ops[it.Operator] {
			t.Errorf("item %d: unknown operator %q", id, it.Operator)
		}
		if it.Spawned && !gadgets[it.Name] {
			t.Errorf("item %d: %q is marked Spawned but is not in GadgetArchetypes", id, it.Name)
		}
	}
	for id, want := range map[uint32]string{ItemReinforcement: "Reinforcement", ItemDefuser: "Defuser", ItemDrone: "Drone"} {
		if ItemNames[id].Name != want {
			t.Errorf("item %d = %q, want %q", id, ItemNames[id].Name, want)
		}
	}
}
