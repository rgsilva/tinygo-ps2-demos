package gokart

import (
	"math"
	"math/rand/v2"
	"testing"
)

func testTrack() *Track {
	t := &Track{}
	t.Straight(20)
	t.Curve(5, 10, 5, 4)
	t.Straight(20)
	return t
}

func TestAccelerateAndLap(t *testing.T) {
	tr := testTrack()
	var k Kart
	for i := 0; i < 60*20; i++ {
		c := tr.Segment(k.Pos).Curve
		k.Update(tr, Input{Accel: true, Right: c > 0, Left: c < 0})
	}
	if k.Speed != MaxSpeed {
		t.Fatalf("speed %v, want %v", k.Speed, float32(MaxSpeed))
	}
	if k.Lap < 1 {
		t.Fatalf("no lap after 20 s at full speed (pos %v)", k.Pos)
	}
	if k.Pos < 0 || k.Pos >= tr.Length() {
		t.Fatalf("pos %v out of range", k.Pos)
	}
}

func TestGrassSlowsDown(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	k := Kart{Speed: MaxSpeed, X: 1.3}
	for i := 0; i < 60*3; i++ {
		k.Update(tr, Input{Accel: true})
	}
	if k.Speed > GrassMax+1 {
		t.Fatalf("speed on grass %v, want <= %v", k.Speed, float32(GrassMax))
	}
}

func TestRailStops(t *testing.T) {
	tr := testTrack()
	k := Kart{Speed: MaxSpeed}
	for i := 0; i < 60*3; i++ {
		k.Update(tr, Input{Accel: true, Right: true})
	}
	if k.X > RailX || k.X < 0 {
		t.Fatalf("x %v beyond the rail %v", k.X, float32(RailX))
	}
	if k.Speed >= MaxSpeed {
		t.Fatalf("no speed penalty at the rail")
	}
}

func TestCurvePullsOutward(t *testing.T) {
	tr := testTrack()
	k := Kart{Speed: MaxSpeed, Pos: 25 * SegmentLength}
	k.Update(tr, Input{Accel: true})
	if k.X >= 0 {
		t.Fatalf("a right curve should pull left, x %v", k.X)
	}
}

func TestSteerRamps(t *testing.T) {
	tr := testTrack()
	var k Kart
	k.Update(tr, Input{Left: true})
	if k.Steer >= 0 || k.Steer <= -1 {
		t.Fatalf("steer after one step %v", k.Steer)
	}
	for i := 0; i < 60; i++ {
		k.Update(tr, Input{Left: true})
	}
	if k.Steer != -1 {
		t.Fatalf("steer not at full lock: %v", k.Steer)
	}
}

func TestDriveLaps(t *testing.T) {
	tr := testTrack()
	tr.Curve(20, 40, 20, 5)
	r := NewRace(tr, 1, 5, 1)
	k := &r.Karts[0]
	for i := 0; i < 60*30; i++ {
		r.Step([]Input{r.Drive(0, 0, 1)})
		if k.X > RailX || k.X < -RailX {
			t.Fatalf("bot hit the rail at step %d, x %v", i, k.X)
		}
	}
	if k.Lap < 2 {
		t.Fatalf("bot did %d laps in 30 s", k.Lap)
	}
}

func TestCollisionSlowsTheRearKart(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 5, 1)
	r.Karts[0] = Kart{Pos: 1000, X: 0, Speed: MaxSpeed / 2}
	r.Karts[1] = Kart{Pos: 1000 - KartLength/2, X: 0.1, Speed: MaxSpeed}
	r.Step(nil)
	if r.Karts[1].Speed > r.Karts[0].Speed {
		t.Fatalf("rear kart still faster: %v vs %v", r.Karts[1].Speed, r.Karts[0].Speed)
	}
	if r.Karts[0].Speed <= MaxSpeed/2 {
		t.Fatalf("front kart got no push: %v", r.Karts[0].Speed)
	}
	if len(r.Bumps) != 1 || r.Bumps[0] != (Bump{Rear: 1, Front: 0}) {
		t.Fatalf("bumps %v", r.Bumps)
	}
	if r.Karts[1].X <= 0.1 || r.Karts[0].X >= 0 {
		t.Fatalf("karts not pushed apart: %v %v", r.Karts[0].X, r.Karts[1].X)
	}
}

func TestPositions(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 3, 5, 1)
	r.Karts[0] = Kart{Pos: 500, Lap: 1}
	r.Karts[1] = Kart{Pos: 19000, Lap: 0}
	r.Karts[2] = Kart{Pos: 600, Lap: 1}
	if p := []int{r.Position(0), r.Position(1), r.Position(2)}; p[0] != 2 || p[1] != 3 || p[2] != 1 {
		t.Fatalf("positions %v", p)
	}
}

func TestBotsRaceWithoutSticking(t *testing.T) {
	tr := testTrack()
	r := NewRace(tr, 5, 3, 1)
	in := make([]Input, 5)
	for i := 0; i < 60*40; i++ {
		for j := range in {
			in[j] = r.Drive(j, float32(j%2)-0.5, 0.9+0.025*float32(j))
		}
		r.Step(in)
	}
	for j := range r.Karts {
		if r.Karts[j].Lap < 2 {
			t.Fatalf("kart %d only on lap %d after 40 s (speed %v)", j, r.Karts[j].Lap, r.Karts[j].Speed)
		}
	}
}

func TestRaceFinishes(t *testing.T) {
	tr := &Track{}
	tr.Straight(30)
	r := NewRace(tr, 1, 2, 1)
	in := []Input{{Accel: true}}
	for i := 0; i < 60*60 && !r.Done(); i++ {
		r.Step(in)
	}
	if !r.Done() {
		t.Fatalf("race not done after 60 s, lap %d", r.Karts[0].Lap)
	}
	for i := 0; i < 60*10; i++ {
		r.Step(nil)
	}
	if s := r.Karts[0].Speed; s < MaxSpeed*0.6 || s > MaxSpeed*FinishedCruise+1 {
		t.Fatalf("finished kart not cruising by itself: %v", s)
	}
}

func TestBoxGivesAnItemAndRespawns(t *testing.T) {
	tr := &Track{}
	tr.Straight(50)
	tr.AddBox(10, 0)
	r := NewRace(tr, 1, 3, 1)
	r.Karts[0] = Kart{Pos: 9*SegmentLength + 100, X: 0, Speed: MaxSpeed}
	r.Step(nil)
	if r.Karts[0].Item == ItemNone || r.Karts[0].Rolling != RollFrames {
		t.Fatalf("no item roll after driving through the box: item %d rolling %d", r.Karts[0].Item, r.Karts[0].Rolling)
	}
	if len(r.Pickups) != 1 || r.Boxes[0].Respawn != BoxRespawn {
		t.Fatalf("pickups %v, box respawn %d", r.Pickups, r.Boxes[0].Respawn)
	}
	// A press during the roll hurries it but does not use the item.
	item := r.Karts[0].Item
	r.Step([]Input{{Use: true}})
	if r.Karts[0].Item != item || r.Karts[0].Rolling != RollHurry {
		t.Fatalf("press during the roll: item %d rolling %d", r.Karts[0].Item, r.Karts[0].Rolling)
	}
	for i := 0; i < RollHurry; i++ {
		r.Step(nil)
	}
	r.Step([]Input{{Use: true}})
	if r.Karts[0].Item == ItemNone {
		t.Fatalf("a press right after the roll fired the item")
	}
	for i := 0; i < UseCooldown; i++ {
		r.Step(nil)
	}
	r.Step([]Input{{Use: true}})
	if r.Karts[0].Item != ItemNone {
		t.Fatalf("item not used after the roll and the cooldown")
	}
	r.Karts[0].Item = ItemNone
	// A second kart right behind finds the box gone.
	r.Karts = append(r.Karts, Kart{Pos: 9*SegmentLength + 100, X: 0, Speed: MaxSpeed})
	r.prev = append(r.prev, 0)
	r.Step(nil)
	if r.Karts[1].Item != ItemNone {
		t.Fatalf("the taken box gave another item")
	}
}

func TestMissileHitsTheKartAhead(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0.2, Speed: MaxSpeed / 2, Item: ItemMissile, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 + 6*SegmentLength, X: -0.3, Speed: MaxSpeed / 2}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if len(r.Missiles) != 1 || r.Karts[0].Item != ItemNone {
		t.Fatalf("missile not fired: %v item %d", r.Missiles, r.Karts[0].Item)
	}
	if r.Missiles[0].Dir != 1 {
		t.Fatalf("missile direction %v", r.Missiles[0].Dir)
	}
	for i := 0; i < 120 && r.Karts[1].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart ahead was not hit (missiles %v)", r.Missiles)
	}
	if len(r.Missiles) != 0 {
		t.Fatalf("missile still flying after the hit")
	}
}

func TestShieldTakesAHit(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, Shield: ShieldFrames}
	r.strike(0, ItemOil)
	if r.Karts[0].Shielded() || r.Karts[0].Spin != 0 {
		t.Fatalf("shield did not take the hit: shield %v spin %d", r.Karts[0].Shield, r.Karts[0].Spin)
	}
}

func TestOilSpinsWhoeverDrivesOverIt(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0, Speed: MaxSpeed, Item: ItemOil, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 - 3*SegmentLength, X: 0.1, Speed: MaxSpeed}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if len(r.Oils) != 1 {
		t.Fatalf("oil not dropped")
	}
	for i := 0; i < 60 && r.Karts[1].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart behind did not hit the oil")
	}
	if r.Karts[1].Item != ItemNone {
		t.Fatalf("unexpected item")
	}
	if len(r.Oils) != 0 {
		t.Fatalf("oil still there after the hit")
	}
}

func TestOilStaysAndHitsItsDropper(t *testing.T) {
	tr := &Track{}
	tr.Straight(20)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 1000, Speed: MaxSpeed, Item: ItemOil, Uses: 1}
	r.Step([]Input{{Accel: true, Use: true}})
	for i := 0; i < 60*10 && r.Karts[0].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}})
	}
	if r.Karts[0].Spin == 0 {
		t.Fatalf("the dropper never slipped on its own oil after a lap (oils %v)", r.Oils)
	}
}

func TestBumpPopsTheShield(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 5, 1)
	r.Karts[0] = Kart{Pos: 1000, X: 0, Speed: MaxSpeed / 2, Shield: ShieldFrames}
	r.Karts[1] = Kart{Pos: 1000 - KartLength/2, X: 0.1, Speed: MaxSpeed}
	r.Step(nil)
	if r.Karts[0].Shielded() {
		t.Fatalf("shield survived the bump")
	}
	if len(r.Hits) != 1 || r.Hits[0] != (Hit{Kart: 0, Item: ItemShield}) {
		t.Fatalf("hits %v", r.Hits)
	}
}

func TestBoostRaisesTheTopSpeed(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 50, 1)
	r.Karts[0] = Kart{Pos: 100, Speed: MaxSpeed, Item: ItemBoost, Uses: 1}
	r.Step([]Input{{Accel: true, Use: true}})
	for i := 0; i < 60; i++ {
		r.Step([]Input{{Accel: true}})
	}
	if r.Karts[0].Speed <= MaxSpeed {
		t.Fatalf("no boost: %v", r.Karts[0].Speed)
	}
	for i := 0; i < BoostFrames+120; i++ {
		r.Step([]Input{{Accel: true}})
	}
	if r.Karts[0].Speed != MaxSpeed {
		t.Fatalf("boost did not end: %v", r.Karts[0].Speed)
	}
}

func TestRollIsWeightedByPosition(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 9000}
	r.Karts[1] = Kart{Pos: 1000}
	var leader, last [itemKinds]int
	for i := 0; i < 2000; i++ {
		leader[r.roll(0)]++
		last[r.roll(1)]++
	}
	if leader[ItemMissile] >= last[ItemMissile] || leader[ItemOil] <= last[ItemOil] {
		t.Fatalf("weights look wrong: leader %v last %v", leader, last)
	}
}

func TestBotDropsOilEventually(t *testing.T) {
	tr := &Track{}
	tr.Straight(200)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 1000, Speed: MaxSpeed, Item: ItemOil, Uses: 1}
	for i := 0; i < 700 && r.Karts[0].Item != ItemNone; i++ {
		r.Step([]Input{r.Drive(0, 0, 1)})
	}
	if r.Karts[0].Item != ItemNone {
		t.Fatalf("a lone bot held its oil for over 700 frames")
	}
}

func TestRearMissileHitsTheKartBehind(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0.2, Speed: MaxSpeed / 2, Item: ItemRearMissile, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 - 6*SegmentLength, X: -0.3, Speed: MaxSpeed / 2}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if len(r.Missiles) != 1 || r.Missiles[0].Dir != -1 {
		t.Fatalf("rear missile not fired: %v", r.Missiles)
	}
	for i := 0; i < 120 && r.Karts[1].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart behind was not hit (missiles %v)", r.Missiles)
	}
}

func TestTripleMissileHasThreeUses(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, Item: base(ItemTripleMissile), Uses: Uses(ItemTripleMissile)}
	for i := 0; i < 3; i++ {
		r.Step([]Input{{Use: true}})
	}
	if len(r.Missiles) != 1 {
		t.Fatalf("presses during the cooldown fired: %d missiles", len(r.Missiles))
	}
	for i := 0; i < 2; i++ {
		for j := 0; j < UseCooldown; j++ {
			r.Step(nil)
		}
		r.Step([]Input{{Use: true}})
	}
	if len(r.Missiles) != 3 || r.Karts[0].Item != ItemNone {
		t.Fatalf("missiles %d, item %d", len(r.Missiles), r.Karts[0].Item)
	}
}

func TestLightningSpinsAndSlowsTheOthers(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 3, 3, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemLightning, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000, Speed: MaxSpeed}
	r.Karts[2] = Kart{Pos: 9000, Speed: MaxSpeed, Star: 100}
	r.Step([]Input{{Use: true}})
	if r.Karts[1].Spin == 0 || r.Karts[1].Slow == 0 {
		t.Fatalf("kart 1 not struck: spin %d slow %d", r.Karts[1].Spin, r.Karts[1].Slow)
	}
	if r.Karts[2].Spin != 0 || r.Karts[0].Spin != 0 {
		t.Fatalf("the star kart or the user was struck")
	}
	for i := 0; i < SpinFrames+60; i++ {
		r.Step(nil)
		r.Karts[1].Speed = MaxSpeed
	}
	r.Step([]Input{{}, {Accel: true}})
	if r.Karts[1].Speed > MaxSpeed*SlowSpeed+1 {
		t.Fatalf("slowed kart at %v", r.Karts[1].Speed)
	}
}

func TestStarIsImmuneAndFast(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 30, 1)
	r.Karts[0] = Kart{Pos: 1000, Speed: MaxSpeed, Item: ItemStar, Uses: 1}
	r.Karts[1] = Kart{Pos: 1000 + 3*SegmentLength, Speed: MaxSpeed / 2}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if r.Karts[0].Star == 0 {
		t.Fatalf("star not raised")
	}
	r.strike(0, ItemOil)
	if r.Karts[0].Spin != 0 {
		t.Fatalf("star kart spun")
	}
	for i := 0; i < 60; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[0].Speed <= MaxSpeed {
		t.Fatalf("no star speed: %v", r.Karts[0].Speed)
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart the star ran into did not spin")
	}
	r.Karts[0].X = 1.3
	before := r.Karts[0].Speed
	r.Step([]Input{{Accel: true}, {Accel: true}})
	if r.Karts[0].Speed < before {
		t.Fatalf("star kart slowed on the grass: %v -> %v", before, r.Karts[0].Speed)
	}
}

func TestBombGoesOffNearAKart(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0, Speed: MaxSpeed, Item: ItemBomb, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 - 8*SegmentLength, X: -0.6, Speed: MaxSpeed}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if len(r.Bombs) != 1 {
		t.Fatalf("bomb not dropped")
	}
	for i := 0; i < 120 && len(r.Explosions) == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if len(r.Explosions) != 1 || r.Karts[1].Spin == 0 || len(r.Bombs) != 0 {
		t.Fatalf("explosions %v, kart 1 spin %d, bombs %d", r.Explosions, r.Karts[1].Spin, len(r.Bombs))
	}
}

func TestInkCoversTheKartsAhead(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 3, 3, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemInk, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000}
	r.Karts[2] = Kart{Pos: 500}
	r.Step([]Input{{Use: true}})
	if r.Karts[1].Inked == 0 || r.Karts[2].Inked != 0 || r.Karts[0].Inked != 0 {
		t.Fatalf("inked: %d %d %d", r.Karts[0].Inked, r.Karts[1].Inked, r.Karts[2].Inked)
	}
}

func TestStealTakesTheItemAhead(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemSteal, Uses: 1}
	r.Karts[1] = Kart{Pos: 3000, Item: ItemMissile, Uses: 3}
	r.Step([]Input{{Use: true}})
	if r.Karts[0].Item != ItemMissile || r.Karts[0].Uses != 3 || r.Karts[1].Item != ItemNone {
		t.Fatalf("after the steal: %d x%d, victim %d", r.Karts[0].Item, r.Karts[0].Uses, r.Karts[1].Item)
	}
	if len(r.Stolen) != 1 || len(r.Hits) != 1 || r.Hits[0].Item != ItemSteal {
		t.Fatalf("events: stolen %v hits %v", r.Stolen, r.Hits)
	}
	if r.Karts[0].Coins != 0 {
		t.Fatalf("a steal paid a coin: %d", r.Karts[0].Coins)
	}
}

func TestStealWithNothingToTakeGivesACoin(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 3, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemSteal, Uses: 1}
	r.Step([]Input{{Use: true}})
	if r.Karts[0].Coins != 1 || r.Karts[0].Item != ItemNone {
		t.Fatalf("after the ghost: %d coins, item %d", r.Karts[0].Coins, r.Karts[0].Item)
	}
	if len(r.CoinPickups) != 1 || r.CoinPickups[0] != 0 || len(r.Stolen) != 0 {
		t.Fatalf("events: coins %v stolen %v", r.CoinPickups, r.Stolen)
	}
}

func TestLastPlaceOnlyItems(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 3, 3, 1)
	r.Karts[0] = Kart{Pos: 9000}
	r.Karts[1] = Kart{Pos: 5000}
	r.Karts[2] = Kart{Pos: 1000}
	for i := 0; i < 3000; i++ {
		if k := r.roll(1); k == ItemLightning || k == ItemTripleMissile {
			t.Fatalf("the middle kart rolled a last-place item")
		}
	}
	got := false
	for i := 0; i < 3000 && !got; i++ {
		k := r.roll(2)
		got = k == ItemLightning || k == ItemTripleMissile
	}
	if !got {
		t.Fatalf("the last kart never rolled lightning or the triple missile")
	}
}

func TestShieldExpires(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemShield, Uses: 1}
	r.Step([]Input{{Use: true}})
	if !r.Karts[0].Shielded() {
		t.Fatalf("shield not raised")
	}
	for i := 0; i < ShieldFrames; i++ {
		r.Step(nil)
	}
	if r.Karts[0].Shielded() {
		t.Fatalf("shield still up after its time")
	}
}

func TestMissileHitsTheKartRightAhead(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0, Speed: MaxSpeed, Item: ItemMissile, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 + KartLength*0.8, X: 0.35, Speed: MaxSpeed}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	for i := 0; i < 30 && r.Karts[1].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart right ahead was missed (missiles %v)", r.Missiles)
	}
}

func TestShieldBlocksInk(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 1000, Item: ItemInk, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000, Shield: ShieldFrames}
	r.Step([]Input{{Use: true}})
	if r.Karts[1].Inked != 0 || r.Karts[1].Shielded() {
		t.Fatalf("inked %d shield %d", r.Karts[1].Inked, r.Karts[1].Shield)
	}
}

func TestFakeBoxSpinsButKeepsTheItem(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 2, 3, 1)
	r.Karts[0] = Kart{Pos: 5000, X: 0, Speed: MaxSpeed, Item: ItemFakeBox, Uses: 1}
	r.Karts[1] = Kart{Pos: 5000 - 3*SegmentLength, X: 0.1, Speed: MaxSpeed, Item: ItemBoost, Uses: 1}
	r.Step([]Input{{Accel: true, Use: true}, {Accel: true}})
	if len(r.Fakes) != 1 {
		t.Fatalf("fake box not dropped")
	}
	for i := 0; i < 60 && r.Karts[1].Spin == 0; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[1].Spin == 0 || r.Karts[1].Item != ItemBoost || len(r.Fakes) != 0 {
		t.Fatalf("spin %d item %d fakes %d", r.Karts[1].Spin, r.Karts[1].Item, len(r.Fakes))
	}
}

func TestReserveItem(t *testing.T) {
	tr := &Track{}
	tr.Straight(200)
	for seg := 10; seg < 200; seg += 10 {
		tr.AddBox(seg, 0) // enough boxes that two are not coins
	}
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 9*SegmentLength + 100, Speed: MaxSpeed}
	k := &r.Karts[0]
	for i := 0; i < 400 && (k.Item == ItemNone || k.Reserve == ItemNone); i++ {
		r.Step([]Input{{Accel: true}})
	}
	if k.Item == ItemNone || k.Reserve == ItemNone {
		t.Fatalf("after two boxes: item %d reserve %d", k.Item, k.Reserve)
	}
	first, second := k.Item, k.Reserve
	for k.Rolling > 0 || k.ReserveRolling > 0 || k.Cooldown > 0 {
		r.Step([]Input{{}})
	}
	k.Uses = 1
	r.Step([]Input{{Use: true}})
	if k.Item != second || k.Reserve != ItemNone {
		t.Fatalf("after using %d: item %d reserve %d", first, k.Item, k.Reserve)
	}
}

func TestHillsAndHeight(t *testing.T) {
	tr := &Track{}
	tr.Straight(10)
	tr.Hill(30, 900)
	tr.Straight(10)
	if tr.Segments[0].Y != 0 || tr.Segments[39].Y < 850 || tr.Segments[45].Y != tr.Segments[39].Y {
		t.Fatalf("heights: %v %v %v", tr.Segments[0].Y, tr.Segments[39].Y, tr.Segments[45].Y)
	}
	if h := tr.Height(25 * SegmentLength); h <= 0 || h >= 900 {
		t.Fatalf("height mid-hill %v", h)
	}
}

func TestZoneSlowsUnlessBoosting(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	tr.AddZone(20, 95, -1, 0)
	r := NewRace(tr, 2, 9, 1)
	r.Karts[0] = Kart{Pos: 20 * SegmentLength, X: -0.5, Speed: MaxSpeed}
	r.Karts[1] = Kart{Pos: 20 * SegmentLength, X: -0.5, Speed: MaxSpeed, Boost: BoostFrames}
	for i := 0; i < 60; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[0].Speed > GrassMax+1 {
		t.Fatalf("kart in the zone still at %v", r.Karts[0].Speed)
	}
	if r.Karts[1].Speed < MaxSpeed {
		t.Fatalf("boosting kart slowed in the zone: %v", r.Karts[1].Speed)
	}
}

func TestBotAvoidsTheZone(t *testing.T) {
	tr := &Track{}
	tr.Straight(200)
	tr.AddZone(60, 90, -1, 0.2)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 30 * SegmentLength, X: -0.5, Speed: MaxSpeed}
	for i := 0; i < 60*4; i++ {
		r.Step([]Input{r.Drive(0, -0.5, 1)})
		if idx := tr.Index(r.Karts[0].Pos); idx >= 62 && idx < 90 && tr.InZone(r.Karts[0].Pos, r.Karts[0].X) {
			t.Fatalf("bot drove into the zone at segment %d x %v", idx, r.Karts[0].X)
		}
	}
}

func TestObstacleSlowsAndIsKnockedAway(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	tr.AddObstacle(20, 0, 0.5, 0.6, true)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 19*SegmentLength + 50, X: 0.5, Speed: MaxSpeed}
	r.Step([]Input{{Accel: true}})
	if len(r.PropHits) != 1 || r.Karts[0].Speed > MaxSpeed*0.7 {
		t.Fatalf("hits %v speed %v", r.PropHits, r.Karts[0].Speed)
	}
	r.Karts[0].Pos = 19*SegmentLength + 50
	r.Step([]Input{{Accel: true}})
	if len(r.PropHits) != 0 {
		t.Fatalf("a knocked obstacle hit again")
	}
}

func TestConeIsKnockedAside(t *testing.T) {
	tr := &Track{}
	tr.Straight(200)
	tr.AddCone(20, 0.1)
	r := NewRace(tr, 1, 9, 1)
	r.Karts[0] = Kart{Pos: 18 * SegmentLength, X: 0, Speed: MaxSpeed}
	for i := 0; i < 30 && len(r.ConeHits) == 0; i++ {
		r.Step([]Input{{Accel: true}})
	}
	if len(r.ConeHits) != 1 {
		t.Fatalf("cone not touched")
	}
	c := r.Cones[0]
	if c.X < 0.1+ConeAsideMax*0.9 || c.Pos < 20*SegmentLength+ConeHop/2 {
		t.Fatalf("cone not knocked forward and aside: pos %v x %v", c.Pos, c.X)
	}
	if r.Karts[0].Speed >= MaxSpeed {
		t.Fatalf("no speed lost")
	}
}

func TestCoinsRaiseTheTopSpeed(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 50, 1)
	r.Karts[0] = Kart{Pos: 100, Speed: MaxSpeed, Coins: MaxCoins}
	for i := 0; i < 120; i++ {
		r.Step([]Input{{Accel: true}})
	}
	want := float32(MaxSpeed) * (TopKMH + CoinsKMH) / TopKMH
	if s := r.Karts[0].Speed; s < want*0.999 || s > want*1.001 {
		t.Fatalf("speed with a full purse %v, want %v", s, want)
	}
	r.strike(0, ItemOil)
	if r.Karts[0].Coins != MaxCoins-1 {
		t.Fatalf("a strike did not cost a coin: %d", r.Karts[0].Coins)
	}
}

func TestCoinKicksTheSpeedBriefly(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 50, 1)
	r.Karts[0] = Kart{Pos: 100, Speed: MaxSpeed, Coins: 3}
	r.giveCoin(0)
	k := &r.Karts[0]
	if k.Speed < MaxSpeed*CoinBurstMin || k.Speed > MaxSpeed*CoinBurstMax {
		t.Fatalf("kick %v", k.Speed/MaxSpeed)
	}
	kicked := k.Speed
	r.Step([]Input{{Accel: true}})
	if k.Speed < kicked*0.999 {
		t.Fatalf("the kick was clamped at once: %v", k.Speed/MaxSpeed)
	}
	for i := 0; i < CoinBurst+5; i++ {
		r.Step([]Input{{Accel: true}})
	}
	top := MaxSpeed * (1 + CoinSpeed*float32(k.Coins))
	if k.Burst != 0 || k.Speed > top*1.001 {
		t.Fatalf("after the kick: burst %d speed %v top %v", k.Burst, k.Speed, top)
	}
	k.Coins = MaxCoins
	r.giveCoin(0)
	if k.Burst != 0 || k.Coins != MaxCoins {
		t.Fatalf("a full purse still got a kick: burst %d coins %d", k.Burst, k.Coins)
	}
}

func TestCoinKickOncePerLine(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 50, 1)
	r.Karts[0] = Kart{Pos: 100, Speed: MaxSpeed}
	k := &r.Karts[0]
	r.giveCoin(0)
	first := k.BurstSpeed
	for i := 0; i < 4; i++ {
		r.Step([]Input{{Accel: true}})
		r.giveCoin(0)
	}
	if k.Coins != 5 || k.BurstSpeed != first || k.Burst != CoinBurst-4 {
		t.Fatalf("a line of coins kicked more than once: coins %d burst %d", k.Coins, k.Burst)
	}
	for i := 0; i < CoinBurstGap; i++ {
		r.Step([]Input{{Accel: true}})
	}
	r.giveCoin(0)
	if k.Burst != CoinBurst {
		t.Fatalf("no kick after the gap: burst %d", k.Burst)
	}
}

func TestBulletFliesMidRoadAndSpinsWhatItTouches(t *testing.T) {
	tr := &Track{}
	tr.Straight(200)
	tr.AddCone(40, 0.3)
	r := NewRace(tr, 2, 9, 1)
	r.Karts[0] = Kart{Pos: 20 * SegmentLength, X: -0.8, Speed: MaxSpeed / 2, Item: ItemBullet, Uses: 1}
	r.Karts[1] = Kart{Pos: 30 * SegmentLength, X: 0.1, Speed: MaxSpeed / 2, Shield: ShieldFrames}
	r.Step([]Input{{Use: true, Left: true}, {Accel: true}})
	if r.Karts[0].Bullet == 0 {
		t.Fatalf("bullet not started")
	}
	for i := 0; i < 90; i++ {
		r.Step([]Input{{Left: true}, {Accel: true}})
	}
	k := &r.Karts[0]
	if k.X < -0.05 || k.X > 0.05 || k.Speed < MaxSpeed*1.4 {
		t.Fatalf("bullet at x %v speed %v", k.X, k.Speed)
	}
	if r.Karts[1].Spin == 0 {
		t.Fatalf("the kart in the way did not spin")
	}
	if len(r.ConeHits) == 0 && r.Cones[0].X == 0.3 {
		t.Fatalf("the cone in its sweep was not knocked")
	}
	r.strike(0, ItemOil)
	if k.Spin != 0 {
		t.Fatalf("the bullet was struck")
	}
}

func TestPromotedReserveNeedsAFreshPress(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 9, 1)
	k := &r.Karts[0]
	*k = Kart{Pos: 100, Item: ItemBoost, Uses: 1, Reserve: ItemMissile, ReserveUses: 1, ReserveRolling: RollFrames}
	r.Step([]Input{{Use: true}}) // uses the boost; the reserve is still rolling
	if k.Item != ItemNone || k.Boost == 0 {
		t.Fatalf("boost not used: item %d", k.Item)
	}
	for k.Item == ItemNone {
		r.Step(nil)
	}
	// The frame it moves up, and the next ones: a press must not fire it.
	for f := 0; f < UseCooldown-1; f++ {
		r.Step([]Input{{Use: true}})
		if len(r.Missiles) > 0 {
			t.Fatalf("the promoted missile fired %d frames after moving up", f)
		}
	}
	for k.Cooldown > 0 {
		r.Step(nil)
	}
	r.Step([]Input{{Use: true}})
	if len(r.Missiles) != 1 {
		t.Fatalf("a press after the cooldown did not fire")
	}
}

func TestPressHurriesTheReserveRoll(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 1, 9, 1)
	k := &r.Karts[0]
	*k = Kart{Pos: 100, Reserve: ItemMissile, ReserveUses: 1, ReserveRolling: RollFrames}
	r.Step([]Input{{Use: true}})
	if k.ReserveRolling != RollHurry-1 && k.ReserveRolling != RollHurry {
		t.Fatalf("reserve roll not hurried: %d", k.ReserveRolling)
	}
}

func TestRoadCoinTakenOnce(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	tr.AddCoin(20, 0.1)
	r := NewRace(tr, 2, 9, 1)
	r.Karts[0] = Kart{Pos: 19 * SegmentLength, X: 0, Speed: MaxSpeed}
	r.Karts[1] = Kart{Pos: 18 * SegmentLength, X: 0, Speed: MaxSpeed}
	for i := 0; i < 20; i++ {
		r.Step([]Input{{Accel: true}, {Accel: true}})
	}
	if r.Karts[0].Coins != 1 || r.Karts[1].Coins != 0 || !r.RoadCoins[0].Taken {
		t.Fatalf("coins %d %d taken %v", r.Karts[0].Coins, r.Karts[1].Coins, r.RoadCoins[0].Taken)
	}
}

func TestLeaderNeverRollsAForwardMissile(t *testing.T) {
	tr := &Track{}
	tr.Straight(100)
	r := NewRace(tr, 5, 3, 1)
	for i := range r.Karts {
		r.Karts[i].Pos = 10 * SegmentLength
	}
	r.Karts[0].Pos = 50 * SegmentLength // well ahead
	for i := 0; i < 2000; i++ {
		if item := r.roll(0); item == ItemMissile || item == ItemTripleMissile {
			t.Fatalf("the leader rolled item %d", item)
		}
	}
	r.Karts[0].Pos = 0 // last now
	got := false
	for i := 0; i < 2000 && !got; i++ {
		got = r.roll(0) == ItemMissile
	}
	if !got {
		t.Fatal("the last kart never rolled a missile")
	}
}

func TestCoastKeepsUpWithTheServer(t *testing.T) {
	tr := Courses[0].Build()
	r := NewRace(tr, 2, 3, 1)
	in := make([]Input, 2)
	drive := func() {
		in[0] = r.Drive(0, -0.5, 1)
		in[1] = r.Drive(1, 0.5, 0.95)
	}
	for i := 0; i < 400; i++ {
		drive()
		r.Step(in)
	}
	frozen := r.Karts[1]
	coast := r.Karts[1]
	for i := 0; i < 30; i++ { // half a second without a snapshot
		coast.Coast(tr)
		drive()
		r.Step(in)
	}
	truth := r.Karts[1]
	stale := tr.Wrap(truth.Pos - frozen.Pos)
	off := tr.Wrap(truth.Pos - coast.Pos)
	if off > tr.Length()/2 {
		off = tr.Length() - off
	}
	if stale < 4*SegmentLength {
		t.Fatalf("the kart barely moved in half a second: %v", stale)
	}
	if off > stale/20 {
		t.Fatalf("coasting was off by %v, standing still by %v", off, stale)
	}
	dxCoast, dxFrozen := truth.X-coast.X, truth.X-frozen.X
	if dxCoast < 0 {
		dxCoast = -dxCoast
	}
	if dxFrozen < 0 {
		dxFrozen = -dxFrozen
	}
	if dxCoast > dxFrozen {
		t.Fatalf("coasting drifted sideways by %v, standing still by %v", dxCoast, dxFrozen)
	}
	t.Logf("after half a second: coasting off by %.0f units and %.3f across, frozen by %.0f and %.3f",
		off, dxCoast, stale, dxFrozen)
}

func TestRaceCoastLeavesOneKartAlone(t *testing.T) {
	tr := Courses[0].Build()
	r := NewRace(tr, 3, 3, 1)
	for i := range r.Karts {
		r.Karts[i].Speed = MaxSpeed / 2
	}
	r.Missiles = append(r.Missiles, Missile{Pos: 1000, Life: 100, Dir: 1})
	hero, others, missile := r.Karts[1].Pos, r.Karts[0].Pos, r.Missiles[0].Pos
	r.Coast(1)
	if r.Karts[1].Pos != hero {
		t.Fatal("the kart left out moved")
	}
	if r.Karts[0].Pos <= others || r.Missiles[0].Pos <= missile {
		t.Fatal("the others did not move on")
	}
}

func TestSkillsRankFromEasyToCrazy(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	last := float32(0)
	for level := SkillEasy; level < Skills; level++ {
		b := NewBot(rng, 0, 4, level)
		slowest := NewBot(rng, 3, 4, level)
		if b.top <= last {
			t.Fatalf("%s is not faster than the level below: %v", SkillNames[level], b.top)
		}
		if slowest.top >= b.top {
			t.Fatalf("%s: the last bot is not slower than the first", SkillNames[level])
		}
		if b.delay > skills[level].delay {
			t.Fatalf("%s: reaction %d frames", SkillNames[level], b.delay)
		}
		last = b.top
	}
	crazy := NewBot(rng, 0, 4, SkillCrazy)
	hard := NewBot(rng, 0, 4, SkillHard)
	if d := (crazy.top - hard.top) * TopKMH; d < CrazyKMH-0.01 || d > CrazyKMH+0.01 {
		t.Fatalf("crazy is %v km/h faster than hard", d)
	}
	if b := NewBot(rng, 0, 4, 99); b.top != NewBot(rng, 0, 4, SkillNormal).top {
		t.Fatal("an unknown skill is not normal")
	}
}

func TestHarderBotsCoverMoreGround(t *testing.T) {
	// A plain track, no item boxes: this is about the driving.
	track := func() *Track {
		tr := &Track{}
		tr.Straight(200)
		tr.Curve(40, 80, 40, 3)
		tr.Straight(100)
		tr.Curve(40, 80, 40, -4)
		tr.Straight(200)
		return tr
	}
	far := func(level int) float32 {
		tr := track()
		r := NewRace(tr, 4, 9, 3)
		rng := rand.New(rand.NewPCG(7, 9))
		bots := make([]Bot, 4)
		for i := range bots {
			bots[i] = NewBot(rng, i, len(bots), level)
		}
		in := make([]Input, 4)
		for f := 0; f < Countdown+60*30; f++ {
			for i := range bots {
				in[i] = bots[i].Input(rng, r, i, f)
			}
			if f < Countdown {
				for i := range in {
					in[i] = Input{}
				}
			}
			r.Step(in)
		}
		var total float32
		for i := range r.Karts {
			total += float32(r.Karts[i].Lap)*tr.Length() + r.Karts[i].Pos
		}
		return total / float32(len(r.Karts))
	}
	last := float32(0)
	for level := SkillEasy; level < Skills; level++ {
		d := far(level)
		t.Logf("%s bots covered %.0f segments in half a minute", SkillNames[level], d/SegmentLength)
		if d <= last {
			t.Fatalf("%s bots were no faster than the level below", SkillNames[level])
		}
		last = d
	}
}

// A class scales the top speed: at 200cc a kart on a straight covers
// half as much ground again as at 100cc, and a snapshot applied to the
// race keeps the class.
func TestClassScalesTheTopSpeed(t *testing.T) {
	track := &Track{}
	track.Straight(4000)
	run := func(class int) float32 {
		r := NewRace(track, 1, 3, 1)
		r.SetClass(class)
		in := []Input{{Accel: true}}
		for i := 0; i < 1200; i++ {
			r.Step(in)
		}
		return r.Karts[0].Speed
	}
	fast, normal := run(3), run(ClassNormal)
	if fast < normal*1.45 || fast > normal*1.55 {
		t.Errorf("200cc top speed %.0f against 100cc %.0f: not 1.5 times", fast, normal)
	}
}

// A boost pad speeds a kart up, and a slow patch holds it back: three
// karts drive the same straight, one over each and one on plain road.
func TestPadsSpeedUpAndHoldBack(t *testing.T) {
	track := &Track{}
	track.Straight(600)
	track.AddPad(40, 60, -1, 1, false)
	track.AddPad(140, 200, -1, 1, true)
	run := func(from, to int) float32 {
		r := NewRace(track, 1, 3, 1)
		k := &r.Karts[0]
		k.Pos, k.Speed = float32(from)*SegmentLength, MaxSpeed*0.8
		in := []Input{{Accel: true}}
		for k.Pos < float32(to)*SegmentLength {
			r.Step(in)
		}
		return k.Speed
	}
	plain, boosted, slowed := run(300, 360), run(20, 80), run(120, 220)
	if boosted <= plain*1.1 {
		t.Errorf("over a pad %.0f against %.0f on plain road: no boost", boosted, plain)
	}
	if slowed >= plain*0.8 {
		t.Errorf("in a slow patch %.0f against %.0f on plain road: not held back", slowed, plain)
	}
}

// Every course's pads are on the road and inside it.
func TestCoursePadsAreOnTheRoad(t *testing.T) {
	for _, c := range Courses {
		track := c.Build()
		for _, p := range track.Pads {
			if p.From < 0 || p.To > len(track.Segments) || p.From >= p.To {
				t.Errorf("%s: a pad over segments %d..%d", c.Name, p.From, p.To)
			}
			if p.X0 < -RailX || p.X1 > RailX || p.X0 >= p.X1 {
				t.Errorf("%s: a pad across %.2f..%.2f", c.Name, p.X0, p.X1)
			}
		}
	}
}

// The road holds only so many oils and fake boxes: one more drops the
// oldest.
func TestOilAndFakeCapsDropTheOldest(t *testing.T) {
	tr := &Track{}
	tr.Straight(400)
	r := NewRace(tr, 1, 3, 1)
	k := &r.Karts[0]
	const drops = MaxOils + 3
	for i := 0; i < drops; i++ {
		k.Pos = float32(i+1) * 5 * SegmentLength
		k.Item, k.Uses = ItemOil, 1
		r.use(0)
		k.Item, k.Uses = ItemFakeBox, 1
		r.use(0)
	}
	if len(r.Oils) != MaxOils || len(r.Fakes) != MaxFakes {
		t.Fatalf("%d oils and %d fakes after %d drops of each", len(r.Oils), len(r.Fakes), drops)
	}
	for i := range r.Oils {
		want := tr.Wrap(float32(drops-MaxOils+i+1)*5*SegmentLength - KartLength)
		if r.Oils[i].Pos != want {
			t.Errorf("oil %d at %.0f, want the drop at %.0f", i, r.Oils[i].Pos, want)
		}
	}
	for i := range r.Fakes {
		want := tr.Wrap(float32(drops-MaxFakes+i+1)*5*SegmentLength - KartLength)
		if r.Fakes[i].Pos != want {
			t.Errorf("fake %d at %.0f, want the drop at %.0f", i, r.Fakes[i].Pos, want)
		}
	}
}

// The spin table holds the formula it was built from.
func TestSpinWobbleTable(t *testing.T) {
	for i := 0; i <= SpinFrames; i++ {
		if want := float32(math.Sin(float64(i) * 0.35)); spinWobble(i) != want {
			t.Fatalf("spin %d: %v, want %v", i, spinWobble(i), want)
		}
	}
	// Out of range (a snapshot carries a spin in a byte) is clamped.
	if spinWobble(-1) != spinWobble(0) || spinWobble(SpinFrames+50) != spinWobble(SpinFrames) {
		t.Fatal("the index is not bounded")
	}
}

// A dropped oil lets the kart that dropped it go: at the top class a
// step is as long as a kart, and the sweep would catch the dropper on
// the tick it dropped it. The kart behind still slips on it.
func TestADroppedOilSparesItsOwner(t *testing.T) {
	tr := &Track{}
	tr.Straight(600)
	r := NewRace(tr, 2, 3, 1)
	r.SetClass(Classes - 1)
	top := r.Karts[0].top()
	r.Karts[0].Pos, r.Karts[0].X, r.Karts[0].Speed = 20000, 0, top
	r.Karts[0].Item, r.Karts[0].Uses = ItemOil, 1
	r.Karts[1].Pos, r.Karts[1].X, r.Karts[1].Speed = 20000-3*SegmentLength, 0, top
	in := []Input{{Accel: true, Use: true}, {Accel: true}}
	r.Step(in)
	if len(r.Oils) != 1 {
		t.Fatal("the oil was not dropped")
	}
	in[0].Use = false
	hit := 0
	for i := 0; i <= ItemArm; i++ {
		if r.Karts[0].Spin > 0 {
			t.Fatalf("the dropper slipped on its own oil after %d ticks", i)
		}
		if hit == 0 && r.Karts[1].Spin > 0 {
			hit = i
		}
		r.Step(in)
	}
	if hit == 0 {
		t.Fatal("the kart behind never hit the oil")
	}
	t.Logf("the kart behind hit the oil after %d ticks", hit)
}
