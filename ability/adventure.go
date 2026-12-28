package ability

import (
	"strings"

	"github.com/goplease-game/game-server/ability/status"
)

// The abilities of the adventure, the dungeon crawl. They are a list of
// their own: a change to an ability of the arena does not touch the one of
// the same name here, nor the other way round, and an ability may be in one
// list only. Parties of the arena cannot take them: Exists and All know
// only the arena's.
//
// An ability made after one of the arena names it as its Base, and is
// carried out by the same handler until it has one of its own. They have no
// AttackReq: what a hero may use, their gear says.
//
// They have levels, see AtLevel and gains. The numbers in their descriptions are
// filled in by level, see describe.

// adventurePrefix begins the ID of every ability of the adventure.
const adventurePrefix = "adventure_"

// The abilities of the adventure.
const (
	AdventureFortify     ID = adventurePrefix + "fortify"
	AdventureProvoke     ID = adventurePrefix + "provoke"
	AdventureShieldBash  ID = adventurePrefix + "shield_bash"
	AdventurePowerPush   ID = adventurePrefix + "power_push"
	AdventureBattleCry   ID = adventurePrefix + "battle_cry"
	AdventureVenomBlade  ID = adventurePrefix + "venom_blade"
	AdventurePurify      ID = adventurePrefix + "purify"
	AdventurePurge       ID = adventurePrefix + "purge"
	AdventureDisrupt     ID = adventurePrefix + "disrupt"
	AdventureHeal        ID = adventurePrefix + "heal"
	AdventureHuntersMark ID = adventurePrefix + "hunters_mark"
	AdventureHaste       ID = adventurePrefix + "haste"
	AdventureShadowStep  ID = adventurePrefix + "shadow_step"

	// Those of the weapons.
	AdventureIdolihuSpin   ID = adventurePrefix + "idolihu_spin"
	AdventureGangUp        ID = adventurePrefix + "gang_up"
	AdventureEliminate     ID = adventurePrefix + "eliminate"
	AdventurePiercingShot  ID = adventurePrefix + "piercing_shot"
	AdventureHamstringShot ID = adventurePrefix + "hamstring_shot"
	AdventureFireball      ID = adventurePrefix + "fireball"

	AdventureUndyingWill    ID = adventurePrefix + "undying_will"
	AdventureFrenzy         ID = adventurePrefix + "frenzy"
	AdventureCoverFire      ID = adventurePrefix + "cover_fire"
	AdventureOpportunity    ID = adventurePrefix + "opportunity"
	AdventureFocusField     ID = adventurePrefix + "focus_field"
	AdventureBottomlessVial ID = adventurePrefix + "bottomless_vial"
	AdventureExecutioner    ID = adventurePrefix + "executioner"
	AdventureBodyguard      ID = adventurePrefix + "bodyguard"
	AdventureSteadyAim      ID = adventurePrefix + "steady_aim"

	// Those of the foes: no hero has them.
	AdventureBite            ID = adventurePrefix + "bite"
	AdventureVenomousBite    ID = adventurePrefix + "venomous_bite"
	AdventureGrapplingHook   ID = adventurePrefix + "grappling_hook"
	AdventureCorpseExplosion ID = adventurePrefix + "corpse_explosion"

	// Those of the last foes of the dungeon, made after none of the arena's.
	AdventureBloodthirst ID = adventurePrefix + "bloodthirst"
	AdventureDevour      ID = adventurePrefix + "devour"
	AdventureRaiseDead   ID = adventurePrefix + "raise_dead"
)

// CreatureBite is no ability, but the picture and the effect of AdventureBite.
const CreatureBite ID = "creature_bite"

// Those of the abilities made after none of the arena's.
const (
	Bloodthirst ID = "bloodthirst"
	Devour      ID = "devour"
	RaiseDead   ID = "raise_dead"
)

// adventure holds every ability of the adventure.
var adventure = map[ID]Ability{
	AdventureFortify: {
		Base:        Fortify,
		Type:        Skill,
		Name:        "Fortify",
		Description: "You and allies within {radius} gain +{shield} Shield. Shield decays by 1 at the end of turn.",
		Cooldown:    3,
		Activation:  Instant,
		TargetMode:  TargetAlliesAndSelf,
		Area:        AreaCircle,
		AreaRadius:  2,
		Effect:      Effect{AddShield: 4},
	},
	AdventureProvoke: {
		Base:        Provoke,
		Type:        Skill,
		Name:        "Provoke",
		Description: "Forces enemies within {radius} to target you with their next direct-damage attack on their turn.[ You gain +{shield} Shield.]",
		Cooldown:    2,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  Instant,
		Area:        AreaCircle,
		AreaRadius:  1,
	},
	AdventureShieldBash: {
		Base:        ShieldBash,
		Type:        Skill,
		Name:        "Shield Bash",
		Description: "Stuns an enemy, preventing their next action.[ Deals {damage} damage.]",
		Cooldown:    2,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Stunned},
	},
	AdventurePowerPush: {
		Base:           PowerPush,
		Type:           Skill,
		Name:           "Power Push",
		Description:    "Deals {damage} damage and pushes the target back 1 tile. If the target cannot be pushed, deals {alt} damage instead and stuns.",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "2/3",
		Effect:         Effect{DealDamage: 2, DealAltDamage: 3, ApplyStatus: status.Stunned},
	},
	AdventureBattleCry: {
		Base:        BattleCry,
		Type:        Skill,
		Name:        "Battle Cry",
		Description: "Grants +{status} Attack to you and allies within {radius} for {turns}. Whoever attacks an enemy keeps the bonus until the battle ends.",
		Cooldown:    3,
		TargetMode:  TargetAllies,
		Activation:  Instant,
		Area:        AreaCircle,
		AreaRadius:  2,
		Effect:      Effect{ApplyStatus: status.Rallied},
	},
	AdventureVenomBlade: {
		Base:        VenomBlade,
		Type:        Skill,
		Name:        "Venom Blade",
		Description: "Poisons an enemy for your ATK[ +{more}]. At the start of each of its turns the poison deals its strength as damage, ignoring Shield, then weakens by 1. Reapplying keeps the stronger poison.",
		Cooldown:    2,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Poisoned},
	},
	AdventurePurify: {
		Base:        Purify,
		Type:        Skill,
		Name:        "Purify",
		Description: "Removes all negative status effects from the target ally or self, restores {heal} HP, and grants immunity to new debuffs for {turns}.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{HealHP: 2, ApplyStatus: status.DebuffWard},
	},
	AdventurePurge: {
		Base:        Purge,
		Type:        Spell,
		Name:        "Purge",
		Description: "Removes all positive effects from target enemy.[ Deals {damage} damage.]",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
	},
	AdventureDisrupt: {
		Base:        Disrupt,
		Type:        Spell,
		Name:        "Disrupt",
		Description: "Breaks the target enemy's focus: on its next turn it can only move and use its basic attack.[ Deals {damage} damage.]",
		Cooldown:    3,
		Range:       3,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Disrupted},
	},
	AdventureHeal: {
		Base:        Heal,
		Type:        Spell,
		Name:        "Heal",
		Description: "Restores {heal} HP to the target ally or self.",
		Cooldown:    2,
		Range:       3,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{HealHP: 5},
	},
	AdventureHuntersMark: {
		Base:        HuntersMark,
		Type:        Skill,
		Name:        "Hunter's Mark",
		Description: "Marks a target. You and allies deal +{status} damage to it. Whoever kills it gains +{status} Attack until the battle ends.",
		Cooldown:    3,
		Range:       3,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Marked},
	},
	AdventureHaste: {
		Base:        Haste,
		Type:        Spell,
		Name:        "Haste",
		Description: "Target ally or yourself gains +{status} to its Move Points for the rest of the battle, starting right away. Does not stack.",
		Cooldown:    2,
		Range:       2,
		TargetMode:  TargetAlliesAndSelf,
		Activation:  SelectAllyOrSelf,
		Effect:      Effect{ApplyStatus: status.Hasted},
	},
	AdventureShadowStep: {
		Base:        ShadowStep,
		Type:        Spell,
		Name:        "Shadow Step",
		Description: "Teleport to the target cell. Gains +{atk} Attack until the battle ends if landing adjacent to an enemy.",
		Cooldown:    3,
		Range:       3,
		Activation:  SelectFreeCell,
		AreaRadius:  1,
		Effect:      Effect{AddAtk: 1},
	},

	AdventureIdolihuSpin: {
		Base:           IdolihuSpin,
		Type:           Skill,
		Name:           "Idolihu Spin",
		Description:    "Strikes all adjacent enemies in a single sweeping motion.[ Deals +{bonus} damage.]",
		Cooldown:       2,
		TargetMode:     TargetEnemies,
		Activation:     Instant,
		TargetsCorpses: true,
		Area:           AreaCircle,
		AreaRadius:     1,
		DamageHint:     HintCurrentATK,
	},
	AdventureGangUp: {
		Base:           GangUp,
		Type:           Skill,
		Name:           "Gang Up",
		Description:    "Strikes an enemy. Deals +{bonus} damage if an ally is on the opposite side of it.",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "ATK/ATK+2",
		Effect:         Effect{BonusDamage: 2},
	},
	AdventureEliminate: {
		Base:           Eliminate,
		Type:           Skill,
		Name:           "Eliminate",
		Description:    "Deals {damage} damage. If it kills the enemy, you may act again this turn.",
		Cooldown:       2,
		Range:          1,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "3",
		Effect:         Effect{DealDamage: 3, AddAP: 1},
	},
	AdventurePiercingShot: {
		Base:           PiercingShot,
		Type:           Skill,
		Name:           "Piercing Shot",
		Description:    "Deals {damage} damage to each enemy in a straight line up to {radius} long.",
		Cooldown:       2,
		TargetMode:     TargetEnemies,
		Activation:     SelectAny,
		TargetsCorpses: true,
		Area:           AreaLine,
		AreaRadius:     3,
		DamageHint:     "3",
		Effect:         Effect{DealDamage: 3},
	},
	AdventureHamstringShot: {
		Base:           HamstringShot,
		Type:           Skill,
		Name:           "Hamstring Shot",
		Description:    "Deals {damage} damage and keeps the target from moving for {turns}.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetEnemies,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		DamageHint:     "2",
		Effect:         Effect{DealDamage: 2, ApplyStatus: status.Hamstrung},
	},
	AdventureFireball: {
		Base: Fireball,
		Type: Spell,
		Name: "Fireball",
		Description: "Hurls a fireball at a cell: full damage there and half of it to everyone around, " +
			"friends and yourself too.[ Deals +{bonus} damage.]",
		Cooldown:       3,
		Range:          3,
		Activation:     SelectAny,
		TargetsCorpses: true,
		AreaRadius:     1, // of the blast
		DamageHint:     HintCurrentATK,
	},

	AdventureUndyingWill: {
		Base:        UndyingWill,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Undying Will",
		Description: "When receiving fatal damage, prevent death: set HP to {heal} and gain {shield} Shield.",
		Cooldown:    5,
		Effect:      Effect{HealHP: 1, AddShield: 10},
	},
	AdventureFrenzy: {
		Base:        Frenzy,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Frenzy",
		Description: "Gains +{status} Attack if there are 2 or more enemies within {radius}.",
		AreaRadius:  2,
		Effect:      Effect{ApplyStatus: status.Frenzied},
	},
	AdventureCoverFire: {
		Base:        CoverFire,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Cover Fire",
		Description: "Once per round, counter-attacks the first enemy that strikes an ally within your range, dealing {damage} flat damage.",
		Cooldown:    1,
		PerRound:    true,
		Range:       3,
		DamageHint:  "3",
		Effect:      Effect{DealDamage: 3},
	},
	AdventureOpportunity: {
		Base:        Opportunity,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Opportunity",
		Description: "Once per turn, attacks an adjacent enemy when an ally hits them within melee range.[ Deals +{bonus} damage.]",
		Cooldown:    1,
		Range:       1,
		DamageHint:  HintCurrentATK,
	},
	AdventureFocusField: {
		Base:        FocusField,
		Type:        Spell,
		IsPassive:   true,
		Name:        "Focus Field",
		Description: "Allies starting their turn within {range} of you have their cooldowns reduced by 1 (excluding passive abilities).",
		Range:       1,
	},
	AdventureBottomlessVial: {
		Base:        BottomlessVial,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Bottomless Vial",
		Description: "The first time each round an ally within {radius} takes damage, their maximum HP increases by {hp} until the battle ends and they restore {heal} HP.",
		Cooldown:    1,
		PerRound:    true,
		AreaRadius:  3,
		Effect:      Effect{AddHP: 2, HealHP: 1},
	},
	AdventureExecutioner: {
		Base:        Executioner,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Executioner",
		Description: "Every hit on an enemy at half HP or lower deals +{bonus} damage.",
		Effect:      Effect{BonusDamage: 1},
	},
	AdventureBodyguard: {
		Base:        Bodyguard,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Bodyguard",
		Description: "Allies that end their turn within {range} of you don't lose Shield.",
		Range:       1,
	},
	AdventureSteadyAim: {
		Base:        SteadyAim,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Steady Aim",
		Description: "If you have not moved this turn, your basic attack deals +{bonus} damage.",
		Effect:      Effect{BonusDamage: 1},
	},

	// The basic attack of a beast.
	AdventureBite: {
		Base:           BasicMeleeAttack,
		Looks:          CreatureBite,
		Type:           Skill,
		Name:           "Bite",
		Description:    "Sinks its teeth into a nearby enemy.",
		Range:          1,
		Activation:     SelectEnemy,
		TargetsCorpses: true,
		TargetMode:     TargetEnemies,
		DamageHint:     HintCurrentATK,
	},
	AdventureVenomousBite: {
		Base:        VenomBlade,
		Type:        Skill,
		Name:        "Venomous Bite",
		Description: "Poisons an enemy for the biter's ATK[ +{more}]. At the start of each of its turns the poison deals its strength as damage, ignoring Shield, then weakens by 1. Reapplying keeps the stronger poison.",
		Cooldown:    3,
		Range:       1,
		TargetMode:  TargetEnemies,
		Activation:  SelectEnemy,
		Effect:      Effect{ApplyStatus: status.Poisoned},
	},
	AdventureGrapplingHook: {
		Base:           GrapplingHook,
		Type:           Skill,
		Name:           "Grappling Hook",
		Description:    "Pulls any unit, friend, foe or corpse, up to 2 cells closer. An enemy also takes {damage} damage.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetAny,
		Activation:     SelectAnyUnit,
		TargetsCorpses: true,
		DamageHint:     "1",
		Effect:         Effect{DealDamage: 1, Pull: 2},
	},
	AdventureCorpseExplosion: {
		Base:           CorpseExplosion,
		Type:           Spell,
		Name:           "Corpse Explosion",
		Description:    "Blows up a corpse: it is gone, and every enemy next to it takes {damage} damage.",
		Cooldown:       2,
		Range:          3,
		TargetMode:     TargetCorpses,
		Activation:     SelectAnyUnit,
		TargetsCorpses: true,
		AreaRadius:     1, // of the blast
		DamageHint:     "3",
		Effect:         Effect{DealDamage: 3},
	},

	AdventureBloodthirst: {
		Looks:       Bloodthirst,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Bloodthirst",
		Description: "Every hit restores half of the HP it takes[, and {heal} more].",
	},
	AdventureDevour: {
		Looks:       Devour,
		Type:        Skill,
		IsPassive:   true,
		Name:        "Devour",
		Description: "At the start of its turn, eats a corpse within {radius}: restores {heal} HP and gains +{atk} Attack until the battle ends.",
		AreaRadius:  2,
		Effect:      Effect{HealHP: 6, AddAtk: 1},
	},
	AdventureRaiseDead: {
		Looks:       RaiseDead,
		Type:        Spell,
		IsPassive:   true,
		Name:        "Raise Dead",
		Description: "At the start of its turn, brings the nearest fallen ally within {radius} back with half of their HP.",
		Cooldown:    4,
		AreaRadius:  4,
	},
}

// Is reports whether id is ability base or one made after it, at any level.
func (id ID) Is(base ID) bool {
	id = id.Plain()
	return id == base || strings.HasPrefix(string(id), adventurePrefix) && adventure[id].Base == base
}
