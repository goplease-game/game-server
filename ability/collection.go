package ability

import "github.com/goplease-game/game-server/ability/status"

// Game ability identifiers used to distinguish unique combat skills and spells.
const (
	Unknown          ID = ""
	BasicMeleeAttack ID = "basic_melee_attack"
	BasicRangeAttack ID = "basic_range_attack"
	BasicMagicAttack ID = "basic_magic_attack"

	Fortify     ID = "fortify"
	Provoke     ID = "provoke"
	ShieldBash  ID = "shield_bash"
	UndyingWill ID = "undying_will"

	BattleCry   ID = "battle_cry"
	IdolihuSpin ID = "idolihu_spin"
	PowerPush   ID = "power_push"
	Frenzy      ID = "frenzy"

	PiercingShot  ID = "piercing_shot"
	HuntersMark   ID = "hunters_mark"
	HamstringShot ID = "hamstring_shot"
	CoverFire     ID = "cover_fire"

	ShadowStep  ID = "shadow_step"
	GangUp      ID = "gang_up"
	Eliminate   ID = "eliminate"
	Opportunity ID = "opportunity"

	Translocation ID = "translocation"
	TimeWarp      ID = "time_warp"
	Purge         ID = "purge"
	FocusField    ID = "focus_field"

	Heal           ID = "heal"
	Equalize       ID = "equalize"
	Purify         ID = "purify"
	BottomlessVial ID = "bottomless_vial"

	VenomBlade  ID = "venom_blade"
	Haste       ID = "haste"
	Disrupt     ID = "disrupt"
	Executioner ID = "executioner"
	Bodyguard   ID = "bodyguard"
	SteadyAim   ID = "steady_aim"

	GrapplingHook   ID = "grappling_hook"
	CorpseExplosion ID = "corpse_explosion"
	Fireball        ID = "fireball"
)

// TODO abilities for next iteration
// 1. haste: buff movement
// 2. resurrect
// 3. raize skeleton (counters resurrect)
// 4. push / pull
// 5. chain lighting / chain heal, etc
// 6. DoT & HoT (poison, bleed, regen, etc)
// 7. AoE (volley of arrows, fireball - etc)
// 8. traps
// 9. invisiblity
// 10. clone
// 11. cooldown decrease/increase
// 12. CC (blind, root, etc)
// 13. Silence & disarm
// 14. Thorns
// 15. Life steal
// 16. Alter unit queue
// 17. buff steal, debuff transfer|reflect

// HintCurrentATK defines the placeholder string used in damage hints
// to represent the unit's current attack power.
const HintCurrentATK = "ATK"

// abilities maps each unique ability ID to its corresponding structural configuration and combat rules.
var abilities = map[ID]Ability{
	BasicMeleeAttack: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Strike",
		AttackReq:      AttackMelee,
		Description:    "Delivers direct blow to a nearby enemy.",
		Cooldown:       0,
		Range:          1,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		TargetMode:     TargetEnemies,
		DamageHint:     HintCurrentATK,
	},
	BasicRangeAttack: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Shoot",
		AttackReq:      AttackRanged,
		Description:    "Fires projectile at a distant target.",
		Cooldown:       0,
		Range:          3,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		TargetMode:     TargetEnemies,
		DamageHint:     HintCurrentATK,
	},
	BasicMagicAttack: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Arcane Bolt",
		AttackReq:      AttackRanged,
		Description:    "Hurls bolt of arcane energy.",
		Cooldown:       0,
		Range:          3,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		TargetMode:     TargetEnemies,
		DamageHint:     HintCurrentATK,
	},

	Fortify: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Fortify",
		Description: "You and allies within 2 cells gain +4 Shield. Shield decays by 1 at the end of turn.",
		Cooldown:    3,
		Activation:  Instant,
		TargetMode:  TargetAlliesAndSelf,
		Area:        AreaCircle,
		AreaRadius:  2,
		Effect:      Effect{AddShield: 4},
	},
	Provoke: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Provoke",
		Description: "Forces adjacent enemies to target you with their next direct-damage attack on their turn.",
		Cooldown:    2,
		// Adjacent only: a melee unit two cells away could not reach the
		// provoker with its attack and would be stuck.
		Range:      1,
		TargetMode: TargetEnemies,
		Activation: Instant,
		Area:       AreaCircle,
		AreaRadius: 1,
	},
	ShieldBash: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Shield Bash",
		AttackReq:   AttackMelee,
		Description: "Stuns an enemy, preventing their next action.",
		Cooldown:    2,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Stunned},
	},
	UndyingWill: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Undying Will",
		Description: "When receiving fatal damage, prevent death: set HP to 1 and gain 10 Shield.",
		Cooldown:    5,
		Effect:      Effect{HealHP: 1, AddShield: 10},
	},

	BattleCry: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Battle Cry",
		Description: "Grants +1 Attack to you and nearby allies for 1 turn. Unit that attacks an enemy keeps the bonus permanently.",
		Cooldown:    3,
		TargetMode:  TargetAllies,
		Activation:  Instant,
		Area:        AreaCircle,
		AreaRadius:  2,
		Effect:      Effect{ApplyStatus: status.Rallied},
	},
	IdolihuSpin: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Idolihu Spin",
		AttackReq:      AttackMelee,
		Description:    "Strikes all adjacent enemies in a single sweeping motion.",
		Cooldown:       2,
		TargetMode:     TargetEnemies,
		Activation:     Instant,
		TargetsCorpses: true,
		Area:           AreaCircle,
		AreaRadius:     1,
		DamageHint:     HintCurrentATK,
	},
	PowerPush: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Power Push",
		AttackReq:      AttackMelee,
		Description:    "Deals 2 damage and pushes the target back 1 tile. If the target cannot be pushed, deals 3 damage instead and stuns.",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "2/4",
		Effect:         Effect{DealDamage: 2, DealAltDamage: 3, ApplyStatus: status.Stunned},
	},
	Frenzy: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Frenzy",
		Description: "Gains +1 Attack if there are 2 or more enemies within 2 cells.",
		AreaRadius:  2,
		Effect:      Effect{ApplyStatus: status.Frenzied},
	},

	PiercingShot: {
		Type:      Skill,
		IsPassive: false,
		Name:      "Piercing Shot",
		AttackReq: AttackRanged,
		// TODO rework ATK: 100%/50%/50% -> 4/2/1 | 3/1/1
		Description:    "Fires a piercing shot that deals 3 damage to each enemy in a straight line.",
		Cooldown:       2,
		TargetMode:     TargetEnemies,
		Activation:     SelectAny,
		TargetsCorpses: true,
		Area:           AreaLine,
		AreaRadius:     3,
		DamageHint:     "3",
		Effect:         Effect{DealDamage: 3},
	},
	HuntersMark: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Hunter's Mark",
		Description: "Marks a target. Allies deal +1 damage to the marked unit. The unit that kills the target permanently gains +1 Attack.",
		Cooldown:    3,
		Range:       3,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Marked},
	},
	HamstringShot: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Hamstring Shot",
		AttackReq:      AttackRanged,
		Description:    "Deals 2 damage and prevents the target from moving for 1 turn.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "2",
		Effect:         Effect{DealDamage: 2, ApplyStatus: status.Hamstrung},
	},
	CoverFire: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Cover Fire",
		AttackReq:   AttackRanged,
		Description: "Once per round, counter-attacks the first enemy that strikes an ally within your range, dealing 3 flat damage.",
		Cooldown:    1,
		PerRound:    true,
		Range:       3,
		DamageHint:  "3",
		Effect:      Effect{DealDamage: 3},
	},

	ShadowStep: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Shadow Step",
		Description: "Teleport to the target cell. Gains +1 Attack permanently if landing adjacent to an enemy.",
		Cooldown:    3,
		Range:       3,
		Activation:  SelectFreeCell,
		AreaRadius:  1,
		Effect:      Effect{AddAtk: 1},
	},
	GangUp: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Gang Up",
		AttackReq:      AttackMelee,
		Description:    "Executes a melee attack. Deals +3 bonus damage if an ally is on the opposite side of the target",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "ATK/ATK+3",
		Effect:         Effect{BonusDamage: 3},
	},
	Eliminate: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Eliminate",
		AttackReq:      AttackMelee,
		Description:    "Deals 3 damage. If this attack kills the target, gain 1 AP.",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "3",
		Effect:         Effect{DealDamage: 3, AddAP: 1},
	},
	Opportunity: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Opportunity",
		AttackReq:   AttackMelee,
		Description: "Once per turn, attacks an adjacent enemy when an ally hits them within melee range.",
		Cooldown:    1,
		Range:       1,
		DamageHint:  HintCurrentATK,
	},

	Translocation: {
		Type:           Spell,
		IsPassive:      false,
		Name:           "Translocation",
		Description:    "Swap places with any ally or enemy within range.",
		Cooldown:       2,
		Range:          4,
		TargetMode:     TargetAny,
		Activation:     SelectAnyUnit,
		TargetsCorpses: true,
	},
	TimeWarp: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Time Warp",
		Description: "Target ally gains +1 AP at the start of their next turn. At the end of that turn, their HP, Shield, and position are restored to their state at the start of the turn.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetAllies,
		Activation:  SelectAlly,
		Effect:      Effect{ApplyStatus: status.TemporalAnchor},
	},
	Purge: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Purge",
		Description: "Removes all positive effects from target enemy.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
	},
	FocusField: {
		Type:        Spell,
		IsPassive:   true,
		Name:        "Focus Field",
		Description: "All friendly units starting their turn next to this unit have their cooldowns reduced by 1 (excluding passive abilities).",
		Range:       1,
	},

	// --- SUPPORT ---
	Heal: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Heal",
		Description: "Restores 5 HP to the target ally or self.",
		Cooldown:    2,
		Range:       3,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{HealHP: 5},
	},
	Equalize: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Equalize",
		Description: "Equalizes the HP of you and all allies within 2 cells, setting each to the average HP of the affected units.",
		Cooldown:    2,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  Instant,
		Area:        AreaCircle,
		AreaRadius:  2,
	},
	Purify: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Purify",
		Description: "Removes all negative status effects from the target ally or self, restores 2 HP, and grants immunity to new debuffs for 1 turn.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{HealHP: 2, ApplyStatus: status.DebuffWard},
	},
	BottomlessVial: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Bottomless Vial",
		Description: "The first time each round a friendly unit within 3 cells takes damage, their maximum HP increases by 2 and they restore 1 HP.",
		Cooldown:    1,
		PerRound:    true,
		AreaRadius:  3,
		Effect:      Effect{AddHP: 2, HealHP: 1},
	},

	// --- WILDCARDS: no hero of the default party has them ---
	VenomBlade: {
		Type:        Skill,
		IsPassive:   false,
		Name:        "Venom Blade",
		AttackReq:   AttackMelee,
		Description: "Poisons an enemy for your ATK. At the start of each of its turns the poison deals its strength as damage, ignoring Shield, then weakens by 1. Reapplying keeps the stronger poison.",
		Cooldown:    2,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Poisoned},
	},
	Haste: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Haste",
		Description: "Target ally or yourself gains +1 Move Point for the rest of the battle, starting right away. Does not stack.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{ApplyStatus: status.Hasted},
	},
	Disrupt: {
		Type:        Spell,
		IsPassive:   false,
		Name:        "Disrupt",
		Description: "Breaks the target enemy's focus: on its next turn it can only move and use its basic attack.",
		Cooldown:    3,
		Range:       3,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Disrupted},
	},
	Executioner: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Executioner",
		Description: "Every hit on an enemy at half HP or lower deals +1 damage.",
		Effect:      Effect{BonusDamage: 1},
	},
	Bodyguard: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Bodyguard",
		Description: "Allies that start their turn next to this unit don't lose Shield at the end of that turn.",
		Range:       1,
	},
	SteadyAim: {
		Type:        Skill,
		IsPassive:   true,
		Name:        "Steady Aim",
		AttackReq:   AttackRanged,
		Description: "If this unit has not moved this turn, its basic attack deals +1 damage.",
		Effect:      Effect{BonusDamage: 1},
	},
	GrapplingHook: {
		Type:           Skill,
		IsPassive:      false,
		Name:           "Grappling Hook",
		AttackReq:      AttackRanged,
		Description:    "Pulls any unit, friend, foe or corpse, up to 2 cells towards you. An enemy also takes 1 damage.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetAny,
		Activation:     SelectAnyUnit,
		TargetsCorpses: true,
		DamageHint:     "1",
		Effect:         Effect{DealDamage: 1, Pull: 2},
	},
	CorpseExplosion: {
		Type:           Spell,
		IsPassive:      false,
		Name:           "Corpse Explosion",
		Description:    "Blows up a corpse: it is gone, and every enemy next to it takes 3 damage.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetCorpses,
		Activation:     SelectAnyUnit,
		TargetsCorpses: true,
		// The blast radius around the corpse. No Area: the range is Range.
		AreaRadius: 1,
		DamageHint: "3",
		Effect:     Effect{DealDamage: 3},
	},
	Fireball: {
		Type:      Spell,
		IsPassive: false,
		Name:      "Fireball",
		AttackReq: AttackRanged,
		Description: "Hurls a fireball at a cell: ATK damage there and half ATK (at least 1) to everyone around it. " +
			"Friends, foes, corpses and the caster alike.",
		Cooldown: 3,
		Range:    3,
		// Any cell, empty or not: no TargetMode.
		Activation:     SelectAny,
		TargetsCorpses: true,
		// The blast radius around the cell. No Area: the range is Range.
		AreaRadius: 1,
		DamageHint: HintCurrentATK,
	},
}
