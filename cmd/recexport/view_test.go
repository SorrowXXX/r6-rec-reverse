package main

import (
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// TestViewAt checks the direction through a camera (H-1934).
func TestViewAt(t *testing.T) {
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.05 }
	// A camera of the map turned 90 degrees: it looks along -X at rest.
	s := float32(math.Sqrt(0.5))
	cam := &entity{view: true, mapCam: &mapCamera{}, base: format.SpawnHeader{Quat: [4]float32{0, 0, s, s}}}
	if yaw, pitch, ok := cam.viewAt(1, [2]float32{0.5, -0.175}); !ok || !near(yaw, 180+28.65-360) || !near(pitch, -10.03) {
		t.Errorf("map camera: %v %v %v", yaw, pitch, ok)
	}
	// A drone that turned: it looks along its +Y axis.
	drone := &entity{view: true, base: format.SpawnHeader{Components: []uint32{format.CompObservable, format.CompDriven}}}
	drone.poses = []pose{{t: 0, quat: [4]float32{0, 0, 0, 1}}, {t: 2, quat: [4]float32{0, 0, s, s}}}
	if yaw, pitch, ok := drone.viewAt(1, [2]float32{0, 0.1}); !ok || !near(yaw, 90) || !near(pitch, 5.73) {
		t.Errorf("drone at 1 s: %v %v %v", yaw, pitch, ok)
	}
	if yaw, _, ok := drone.viewAt(3, [2]float32{0, 0}); !ok || !near(yaw, 180) {
		t.Errorf("drone at 3 s: %v %v", yaw, ok)
	}
	if _, _, ok := drone.viewAt(-1, [2]float32{}); ok {
		t.Error("drone before its first pose")
	}
	// A camera stuck on a ceiling: +Z points down, the yaw comes from -Y.
	ceiling := &entity{view: true, base: format.SpawnHeader{Components: []uint32{format.CompObservable}}}
	ceiling.poses = []pose{{t: 0, quat: [4]float32{1, 0, 0, 0}}} // 180 degrees about X: +Z -> -Z, -Y -> +Y
	if yaw, pitch, ok := ceiling.viewAt(0, [2]float32{0.2, 0.5}); !ok || !near(yaw, 90+11.46) || !near(pitch, -90+28.65) {
		t.Errorf("ceiling: %v %v %v", yaw, pitch, ok)
	}
	// Looking straight up: left out.
	floor := &entity{view: true, base: format.SpawnHeader{Components: []uint32{format.CompObservable}}}
	floor.poses = []pose{{t: 0, quat: [4]float32{0, 0, 0, 1}}}
	if _, _, ok := floor.viewAt(0, [2]float32{}); ok {
		t.Error("camera that looks up")
	}
}
