package ability

import "slices"

// Tag is what an ability does, for sorting the catalog by play style.
// An ability can have several.
type Tag string

// Supported ability tags.
const (
	// TagDamage hurts enemies.
	TagDamage Tag = "damage"
	// TagBuff makes the caster or allies stronger.
	TagBuff Tag = "buff"
	// TagDebuff makes an enemy weaker.
	TagDebuff Tag = "debuff"
	// TagHeal restores HP.
	TagHeal Tag = "heal"
	// TagControl takes actions or movement away, or moves units around.
	TagControl Tag = "control"
)

// Tags lists every tag in the order the catalog shows them.
var Tags = []Tag{TagDamage, TagBuff, TagDebuff, TagHeal, TagControl}

// tags holds the tags of every registered ability.
var tags = map[ID][]Tag{
	BasicMeleeAttack: {TagDamage},
	BasicRangeAttack: {TagDamage},
	BasicMagicAttack: {TagDamage},

	Fortify:     {TagBuff},
	Provoke:     {TagControl},
	ShieldBash:  {TagControl},
	UndyingWill: {TagBuff},

	BattleCry:   {TagBuff},
	IdolihuSpin: {TagDamage},
	PowerPush:   {TagDamage, TagControl},
	Frenzy:      {TagBuff},

	PiercingShot:  {TagDamage},
	HuntersMark:   {TagDebuff},
	HamstringShot: {TagDamage, TagControl},
	CoverFire:     {TagDamage},

	ShadowStep:  {TagBuff},
	GangUp:      {TagDamage},
	Eliminate:   {TagDamage},
	Opportunity: {TagDamage},

	Translocation: {TagControl},
	TimeWarp:      {TagBuff},
	Purge:         {TagDebuff},
	FocusField:    {TagBuff},

	Heal:           {TagHeal},
	Equalize:       {TagHeal},
	Purify:         {TagHeal, TagBuff},
	BottomlessVial: {TagHeal, TagBuff},

	VenomBlade:  {TagDamage, TagDebuff},
	Haste:       {TagBuff},
	Disrupt:     {TagControl, TagDebuff},
	Executioner: {TagDamage},
	Bodyguard:   {TagBuff},
	SteadyAim:   {TagDamage},

	GrapplingHook:   {TagControl, TagDamage},
	CorpseExplosion: {TagDamage},
	Fireball:        {TagDamage},

	AdventureBloodthirst: {TagHeal},
	AdventureDevour:      {TagHeal, TagBuff},
	AdventureRaiseDead:   {TagHeal},
}

// HasTag reports whether the ability has tag t.
func (a Ability) HasTag(t Tag) bool {
	return slices.Contains(a.Tags, t)
}
