package ability

// gains are what the abilities of the adventure get better by, by the level
// that brings it; a level not here brings nothing but the way to the next.
// The first level is the ability as it is written in the list.
//
// This is the table to balance the levels by. A thing an ability has none of
// at first may be given too, as long as its handler knows it: every one that
// gives a status takes Status and Turns, those that hit an enemy take Damage.
// Descriptions follow by themselves, see describe.
var gains = map[ID]map[int]Gain{
	BasicMeleeAttack: basicGains,
	BasicRangeAttack: basicGains,
	BasicMagicAttack: basicGains,

	AdventureFortify: {
		2: {Shield: 1}, 3: {Shield: 1}, 4: {Shield: 1}, 5: {Radius: 1}, 6: {Shield: 1},
		7: {Cooldown: -1}, 8: {Shield: 1}, 9: {Shield: 1}, 10: {Shield: 2},
	},
	// Provoke braces the hero for what they call upon themselves.
	AdventureProvoke: {
		2: {Shield: 1}, 3: {Shield: 1}, 4: {Range: 1, Radius: 1}, 5: {Shield: 1}, 6: {Shield: 1},
		7: {Cooldown: -1}, 8: {Shield: 1}, 9: {Shield: 1}, 10: {Range: 1, Radius: 1},
	},
	// Shield Bash gets no shorter cooldown and no longer stun: a foe would
	// never act again.
	AdventureShieldBash: {
		2: {Damage: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 7: {Damage: 1}, 8: {Damage: 1}, 10: {Damage: 2},
	},
	AdventurePowerPush: {
		2: {AltDamage: 1}, 3: {Damage: 1}, 4: {AltDamage: 1}, 5: {Damage: 1}, 6: {AltDamage: 1},
		7: {Damage: 1}, 8: {AltDamage: 1}, 9: {Damage: 1}, 10: {Damage: 1, AltDamage: 2},
	},
	AdventureBattleCry: {
		3: {Radius: 1}, 4: {Turns: 1}, 6: {Status: 1}, 8: {Cooldown: -1}, 9: {Radius: 1}, 10: {Status: 1},
	},
	AdventureVenomBlade: {
		2: {Turns: 1}, 4: {Turns: 1}, 5: {Turns: 1}, 7: {Cooldown: -1}, 8: {Turns: 1}, 10: {Turns: 1},
	},
	AdventurePurify: {
		2: {Heal: 1}, 3: {Range: 1}, 4: {Heal: 1}, 5: {Turns: 1}, 6: {Heal: 1},
		7: {Cooldown: -1}, 8: {Heal: 1}, 9: {Range: 1}, 10: {Heal: 2},
	},
	AdventurePurge: {
		2: {Damage: 1}, 3: {Range: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 6: {Range: 1},
		7: {Cooldown: -1}, 8: {Damage: 1}, 9: {Damage: 1}, 10: {Damage: 1},
	},
	// Disrupt lasts no longer, as Shield Bash.
	AdventureDisrupt: {
		2: {Damage: 1}, 3: {Range: 1}, 4: {Damage: 1}, 5: {Cooldown: -1}, 6: {Range: 1},
		7: {Damage: 1}, 8: {Damage: 1}, 9: {Damage: 1}, 10: {Damage: 1},
	},
	AdventureHeal: {
		2: {Heal: 1}, 3: {Heal: 1}, 4: {Range: 1}, 5: {Heal: 1}, 6: {Heal: 1},
		7: {Cooldown: -1}, 8: {Heal: 1}, 9: {Heal: 1}, 10: {Heal: 2},
	},
	AdventureHuntersMark: {
		3: {Range: 1}, 4: {Cooldown: -1}, 5: {Status: 1}, 7: {Range: 1}, 8: {Cooldown: -1}, 10: {Status: 1},
	},
	AdventureHaste: {
		3: {Range: 1}, 4: {Cooldown: -1}, 5: {Status: 1}, 7: {Range: 1}, 10: {Status: 1},
	},
	AdventureShadowStep: {
		2: {Range: 1}, 4: {Range: 1}, 5: {Atk: 1}, 7: {Cooldown: -1}, 8: {Range: 1}, 10: {Atk: 1},
	},

	AdventureIdolihuSpin: {
		3: {Bonus: 1}, 5: {Bonus: 1}, 7: {Cooldown: -1}, 8: {Bonus: 1}, 10: {Bonus: 1},
	},
	AdventureGangUp: {
		2: {Bonus: 1}, 4: {Bonus: 1}, 5: {Bonus: 1}, 7: {Cooldown: -1}, 8: {Bonus: 1}, 10: {Bonus: 2},
	},
	AdventureEliminate: {
		2: {Damage: 1}, 3: {Damage: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 6: {Damage: 1},
		7: {Cooldown: -1}, 8: {Damage: 1}, 9: {Damage: 1}, 10: {Damage: 2},
	},
	AdventurePiercingShot: {
		2: {Damage: 1}, 3: {Radius: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 6: {Radius: 1},
		7: {Cooldown: -1}, 8: {Damage: 1}, 9: {Damage: 1}, 10: {Damage: 1},
	},
	// Hamstring Shot gets no shorter cooldown, as Shield Bash: a foe would never
	// get anywhere again.
	AdventureHamstringShot: {
		2: {Damage: 1}, 3: {Range: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 6: {Range: 1},
		7: {Damage: 1}, 8: {Damage: 1}, 9: {Damage: 1}, 10: {Damage: 1},
	},
	// The blasts of Fireball and Corpse Explosion get no wider: their effects show
	// those of the arena.
	AdventureFireball: {
		3: {Bonus: 1}, 4: {Range: 1}, 5: {Bonus: 1}, 7: {Cooldown: -1}, 8: {Bonus: 1}, 9: {Range: 1}, 10: {Bonus: 1},
	},

	AdventureUndyingWill: {
		2: {Heal: 1}, 3: {Shield: 2}, 4: {Heal: 1}, 5: {Shield: 2}, 6: {Heal: 1},
		7: {Cooldown: -1}, 8: {Heal: 1}, 9: {Shield: 2}, 10: {Heal: 3, Shield: 4},
	},
	AdventureFrenzy: {
		3: {Radius: 1}, 5: {Status: 1}, 8: {Radius: 1}, 10: {Status: 1},
	},
	AdventureCoverFire: {
		2: {Damage: 1}, 4: {Damage: 1}, 5: {Range: 1}, 6: {Damage: 1}, 8: {Damage: 1}, 10: {Damage: 1},
	},
	AdventureOpportunity: {
		3: {Bonus: 1}, 6: {Bonus: 1}, 10: {Bonus: 1},
	},
	AdventureFocusField: {
		3: {Range: 1}, 5: {Range: 1}, 8: {Range: 1}, 10: {Range: 1},
	},
	AdventureBottomlessVial: {
		2: {Heal: 1}, 3: {HP: 1}, 4: {Heal: 1}, 5: {Radius: 1}, 6: {HP: 1},
		7: {Heal: 1}, 8: {HP: 1}, 9: {Radius: 1}, 10: {HP: 1, Heal: 1},
	},
	AdventureExecutioner: {
		4: {Bonus: 1}, 7: {Bonus: 1}, 10: {Bonus: 1},
	},
	AdventureBodyguard: {
		4: {Range: 1}, 7: {Range: 1}, 10: {Range: 1},
	},
	AdventureSteadyAim: {
		4: {Bonus: 1}, 7: {Bonus: 1}, 10: {Bonus: 1},
	},

	AdventureBite: basicGains,
	// Its poison grows with the ATK of the foe already.
	AdventureVenomousBite: {
		5: {Turns: 1}, 8: {Turns: 1}, 10: {Cooldown: -1},
	},
	AdventureGrapplingHook: {
		2: {Damage: 1}, 3: {Range: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 7: {Range: 1}, 8: {Damage: 1}, 10: {Damage: 1},
	},
	AdventureCorpseExplosion: {
		2: {Damage: 1}, 3: {Range: 1}, 4: {Damage: 1}, 5: {Damage: 1}, 6: {Damage: 1},
		7: {Cooldown: -1}, 8: {Damage: 1}, 9: {Range: 1}, 10: {Damage: 1},
	},
	AdventureBloodthirst: {
		4: {Heal: 1}, 7: {Heal: 1}, 10: {Heal: 1},
	},
	AdventureDevour: {
		2: {Heal: 2}, 3: {Heal: 2}, 4: {Heal: 2}, 5: {Atk: 1}, 6: {Heal: 2},
		7: {Heal: 2}, 8: {Radius: 1}, 9: {Heal: 2}, 10: {Atk: 1},
	},
	AdventureRaiseDead: {
		3: {Radius: 1}, 5: {Cooldown: -1}, 7: {Radius: 1}, 10: {Radius: 2},
	},
}

// basicGains are those of the basic attacks.
var basicGains = map[int]Gain{
	3: {Bonus: 1}, 6: {Bonus: 1}, 8: {Bonus: 1}, 10: {Bonus: 1},
}
