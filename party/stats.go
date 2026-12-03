package party

// Every unit starts from the same base profile and changes it by trading
// weight points: 5 HP, 1 ATK, 1 MP and the ranged upgrade cost one point
// each. A unit's points must add up to zero.
const (
	BaseHP  = 15
	BaseATK = 2
	BaseMP  = 3

	// HPStep is the amount of HP one weight point buys.
	HPStep = 5

	MinHP  = 5
	MinATK = 1
	MinMP  = 1
	MaxMP  = 4

	MeleeRange  = 1
	RangedRange = 3
)

// Weight returns the sum of the unit's weight points. A balanced unit has
// a weight of zero. HP that is not a multiple of HPStep is rounded toward
// the base, so check it separately.
func (u *Unit) Weight() int {
	w := (u.HP-BaseHP)/HPStep + (u.ATK - BaseATK) + (u.MP - BaseMP)
	if u.AttackType == Ranged {
		w++
	}

	return w
}
