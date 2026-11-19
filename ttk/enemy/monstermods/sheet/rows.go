package sheet

import "github.com/Vilsol/go-pob/mod"

// Hand-written. Every value below names its source; see the package comment.

const (
	// Wiki is the PoE wiki's "Monster modifiers" page as read on 2026-11-17. It cites no source and
	// states no patch.
	Wiki = "wiki (Monster modifiers page, read 2026-11-17; cites no source)"
	// PoBConsecrate is PoB's Consecrated Ground on the player: 50% reduced curse effect
	// (CalcPerform.lua:3181), a second source for the wiki's figure.
	PoBConsecrate = Wiki + "; PoB gives the player's Consecrated Ground the same 50% (CalcPerform.lua:3181)"
	// ExileData is the exiledata 3.30.0.2.2 BuffDefinitions export, for a buff's stat names only.
	ExileData = "exiledata 3.30.0.2.2 BuffDefinitions"
)

const msToS = 0.001

// Rows holds every prefix and suffix monster mod with no stats, granted effect, buff template or
// on-death monster in its Mods row.
var Rows = []Row{
	{
		Mod: "MonsterModGainCharges", Relevance: DamageTaken, AppliesTo: "self",
		Schedule: Schedule{Kind: Cooldown, Period: Number{Skill: "EASArchnemesisChargeGeneration", Scale: msToS}, Active: Number{Value: 9, Source: Wiki}},
		Effects: []Effect{
			{Kind: Charges, While: WhileActive, Amount: Number{Value: 3, Source: Wiki}, Note: "frenzy, power or endurance; only endurance charges change damage taken"},
		},
		Text:    []string{"Every 3 seconds adds 3 Frenzy, Power or Endurance charges for 9 seconds"},
		Unknown: []string{"how the charge type is chosen", "what one endurance charge gives a monster"},
	},
	{
		Mod: "MonsterModFrenzied", Relevance: DamageTaken, AppliesTo: "self",
		Schedule: Schedule{Kind: Periodic, Period: Number{Value: 9, Source: Wiki}, Active: Number{Value: 5, Source: Wiki}},
		Effects: []Effect{
			{Kind: EnemyMod, While: WhileActive, ModName: "DamageTaken", ModType: mod.TypeMore, Amount: Number{Value: -50, Source: Wiki},
				Note: "the wiki says reduced; the buff's stat is final (" + ExileData + "), so it is applied as more"},
		},
		Buff: "archnemesis_rampage", BuffStat: "damage_taken_+%_final_from_archnemesis_rampage",
		Text:    []string{"Every 9 seconds become Frenzied for 5 seconds", "40% increased Damage while Frenzied", "25% increased Action Speed while Frenzied", "50% reduced Damage Taken while Frenzied"},
		Unknown: []string{"where in the cycle the monster starts", "every number: the helper monster has no skills, and its buff's values are in no published table"},
	},
	{
		Mod: "MonsterModStrongerMinions", Relevance: ExtraPool, AppliesTo: "pack minions",
		Schedule: Schedule{Kind: Always},
		Effects: []Effect{
			{Kind: MinionLife, While: WhileActive, Amount: Number{Value: 150, Source: Wiki}},
		},
		Text:    []string{"Minions have 40% increased Damage", "Minions have 150% increased maximum Life"},
		Unknown: []string{"the wiki lists it as \"Powerful Minions\"; matched by the meaning of the Id"},
	},
	{
		Mod: "MonsterModRevivesMinions", Relevance: AddsTargets, AppliesTo: "pack minions",
		Schedule: Schedule{Kind: Unknown},
		Text:     []string{"Revives nearby Minions [confirmation needed]"},
		Unknown:  []string{"the wiki lists it as \"Constantly Revives Minions\"; matched by the meaning of the Id", "how often"},
	},
	{
		Mod: "MonsterModSkeletonZombieSummons", Relevance: AddsTargets, AppliesTo: "summons",
		Schedule: Schedule{Kind: Unknown},
		Text:     []string{"Summons Skeletons and Zombies"},
		Unknown:  []string{"how often: the summon skills have no cooldown"},
	},
	{
		Mod: "MonsterModHealingAura", Relevance: Recovery, AppliesTo: "nearby allies, not itself",
		Schedule: Schedule{Kind: Cooldown, Period: Number{Skill: "EASArchnemesisRejuvenatingChargeUp", Scale: msToS}, Active: Number{Value: 2, Source: Wiki}},
		Effects: []Effect{
			{Kind: LifeRegen, While: WhileActive, Amount: Number{Value: 5, Source: Wiki}, Note: "10% of life over 2 seconds"},
		},
		Text: []string{
			"Periodically casts a Healing Nova that causes nearby allies to regenerate 10% of life over 2 seconds",
			"Healing Nova applies a Verdant Spores debuff causing 60% reduced Recovery Rate of Life and Energy Shield for a duration (8 second cooldown, 5 second global cooldown)",
			"Healing Nova does not affect itself",
			"Healing Nova cannot be used if the Monster with this modifier is on full life",
		},
		Unknown: []string{"radius", "the 5 second global cooldown is the wiki's alone"},
	},
	{
		Mod: "MonsterModManaSiphonAura", Relevance: PlayerDebuff, AppliesTo: "player inside the aura",
		Schedule: Schedule{Kind: Always},
		Effects: []Effect{
			{Kind: PlayerEffect, While: WhileActive, Amount: Number{Skill: "ArchnemesisManaDonut", Stat: "mana_degeneration_per_minute_%", Scale: 1.0 / 60}, Note: "percent of maximum mana lost per second"},
		},
		Text: []string{"Surrounded by a Mana Siphoning Ring Aura", "Enemies in the Aura take Lightning Damage Over Time and lose Mana every second", "Enemies standing inside the Ring are not affected by the Aura"},
	},
	{
		Mod: "MonsterModConsecratedGround", Relevance: Recovery, AppliesTo: "allies on the ground",
		Schedule: Schedule{Kind: Cooldown,
			Period: Number{Skill: "ArchnemesisConsecrate", Scale: msToS},
			Active: Number{Skill: "ArchnemesisConsecrate", Stat: "base_skill_effect_duration", Scale: msToS}},
		Effects: []Effect{
			{Kind: LifeRegen, While: WhileActive, Amount: Number{Skill: "ArchnemesisConsecrate", Stat: "life_regeneration_rate_per_minute_%", Scale: 1.0 / 60}},
			{Kind: EnemyMod, While: WhileActive, ModName: "CurseEffectOnSelf", ModType: mod.TypeIncrease, Amount: Number{Value: -50, Source: PoBConsecrate}},
		},
		Text:    []string{"Spawns Consecrated Ground for 6 seconds (6 second cooldown, 4 second global cooldown)", "Consecrated Ground grants 2% Life Regenerated Per Second to Allies and 50% reduced Effect of Curses"},
		Unknown: []string{"whether the monster itself stands in it", "the 4 second global cooldown is the wiki's alone"},
	},
	{
		Mod: "MonsterModHexingEffigy", Relevance: PlayerDebuff, AppliesTo: "player",
		Schedule: Schedule{Kind: Cooldown, Period: Number{Skill: "ArchnemesisEnfeeble", Scale: msToS}, Active: Number{Skill: "ArchnemesisEnfeeble", Stat: "base_skill_effect_duration", Scale: msToS}},
		Effects: []Effect{
			{Kind: PlayerEffect, While: WhileActive, Amount: Number{Skill: "ArchnemesisEnfeeble", Stat: "enfeeble_damage_+%_final"}, Note: "Enfeeble: the player's damage, more"},
			{Kind: PlayerEffect, While: WhileActive, Amount: Number{Skill: "ArchnemesisTemporalChains", Stat: "temporal_chains_action_speed_+%_final"}, Note: "Temporal Chains: the player's action speed, more"},
		},
		Text: []string{
			"Summons an invulnerable Hexing Effigy that places 3 randomly selected Hex areas, chosen randomly from Temporal Chains, Enfeeble, Elemental Weakness, Punishment and Vulnerability",
			"Hexing Effigy can apply 5 additional Curses", "Hexing Effigy has 100% more Effect of Curses",
		},
		Unknown: []string{"which hexes are placed and whether the player stands in them", "whether the effigy's 100% more curse effect applies to these values"},
	},
	{
		Mod: "MonsterModMagmaBarrier", Relevance: ExtraPool, AppliesTo: "self",
		Schedule: Schedule{Kind: UntilDepleted, Return: Number{Value: 10, Source: Wiki}},
		Effects: []Effect{
			{Kind: AddedPool, While: WhileActive, Amount: Number{Skill: "ArchnemesisBubbleShield", Stat: "quick_guard_damage_absorb_limit"}},
			{Kind: PoolShare, While: WhileActive, Amount: Number{Skill: "ArchnemesisBubbleShield", Stat: "quick_guard_damage_absorbed_%"}, Note: "hits only, by the wiki's wording"},
		},
		Text:    []string{"Surrounded by a Magma Barrier that takes 90% of Damage from Hits up to a fixed amount", "When the Magma Barrier is depleted it explodes for massive Fire Damage", "Barrier returns 10 seconds after exploding"},
		Unknown: []string{"how the size is read between level rows: a range until checked in game", "whether damage over time bypasses it"},
	},
	{
		Mod: "MonsterModFleeing", Relevance: Avoidance, AppliesTo: "self",
		Schedule: Schedule{Kind: Periodic, Period: Number{Value: 8, Source: Wiki}, Active: Number{Value: 4, Source: Wiki}},
		Effects: []Effect{
			{Kind: HitAvoid, While: WhileActive, Amount: Number{Value: 75, Source: Wiki}},
			{Kind: EnemyMod, While: WhileActive, ModName: "Evasion", ModType: mod.TypeIncrease, Amount: Number{Value: 1000, Source: Wiki}},
			{Kind: EnemyMod, While: WhileInactive, ModName: "DamageTakenOverTime", ModType: mod.TypeMore, Amount: Number{Value: -50, Source: Wiki}},
		},
		Text: []string{
			"Every 8 seconds Flee for 4 seconds",
			"While fleeing avoid 75% of Damage from Hits, gain 200% increased Movement Speed and 1000% increased Evasion Rating",
			"While fleeing cast Frost Walls targeting players (1.5 second cooldown, 1.5 second global cooldown)",
			"While not fleeing take 50% less damage over time",
		},
		Unknown: []string{"where in the cycle the monster starts", "the helper monster carries only the Frost Wall skills"},
	},
	{Mod: "MonsterModUberMapShaperTouched", Relevance: None,
		Text:    []string{"Spawns apparitions of the Shaper which uses his skills"},
		Unknown: []string{"the wiki lists it as \"Shaper-touched\"; matched by the meaning of the Id"},
	},
	{Mod: "MonsterModApplyRandomMark", Relevance: None,
		Text: []string{"Randomly applies Poacher's Mark, Assassin's Mark or Warlord's Mark (removed when monster dies)"},
	},
	{Mod: "MonsterModFlameBeacon", Relevance: None,
		Text: []string{"Minions create Flame Beacons on Death"},
	},
	{Mod: "MonsterModFrostBeacon", Relevance: None,
		Text: []string{"Rare Minions create Frost Beacons on Death"},
	},
	{Mod: "MonsterModLightningBeacon", Relevance: None,
		Text: []string{"Minions create Lightning Beacons on Death"},
	},
	{Mod: "MonsterModGraspingVines", Relevance: None,
		Text: []string{"Applies Thorned Vines to Enemies, which slows them and causes them to take Chaos Damage over Time (3 second cooldown, 2 second global cooldown)", "Moving will break the Vines over time", "Travel Skills will break all Vines instantly"},
	},
	{Mod: "MonsterModEmpoweringMinions", Relevance: Unclassified,
		Unknown: []string{"no description found, and the row names no helper monster: nothing in the tables to classify it by"}},
	{Mod: "MonsterModBurningGroundTrail", Relevance: None,
		Text: []string{"Leaves a Trail of Burning Ground"},
	},
	{Mod: "MonsterModChilledGroundTrail", Relevance: None,
		Text: []string{"Leaves a Trail of Chilled Ground"},
	},
	{Mod: "MonsterModShockedGroundTrail", Relevance: None,
		Text: []string{"Leaves a Trail of Shocked Ground"},
	},
	{Mod: "MonsterModIcePrison", Relevance: None,
		Text: []string{"Periodically creates a barrier of Ice around the player for 5 seconds (10 second cooldown)"},
	},
	{Mod: "MonsterModShroudWalker", Relevance: None,
		Text: []string{"Teleports to distant Enemies creating a Smoke Cloud (3 second cooldown)"},
	},
	{Mod: "MonsterModMirrorImage", Relevance: None,
		Text: []string{"Periodically creates several clones (8 second cooldown)", "Clones disappear after 5 seconds and do not drop items or grant experience", "Clones do not inherit mods from the original monster"},
	},
	{Mod: "MonsterModFireMortar", Relevance: None,
		Text: []string{"Periodically Fires a Nova of Fire Mortars (6 second cooldown)"},
	},
	{Mod: "MonsterModDetonateCorpses", Relevance: None,
		Text: []string{"Creates Corpses nearby (10 second cooldown)", "Ignites nearby Corpses (green effect), detonating them after a short duration"},
	},
	{Mod: "MonsterModVolatileFlameblood", Relevance: None,
		Text: []string{"Periodically spawns an Exploding Orb from behind the monster that chases the player while within 70 units of a player, accelerating over time (9 second cooldown)"},
	},
	{Mod: "MonsterModStormHerald", Relevance: None,
		Text: []string{"Casts Lightning Storms targeting Enemies"},
	},
	{Mod: "MonsterModHeraldingMinionTotems", Relevance: None,
		Text: []string{"Rare pack Minions spawn up to 5 Invulnerable Totems on death that cast a Lightning Nova Spell", "Totems can use Lightning Warp", "Totems despawn on death"},
	},
	{Mod: "MonsterModSummonEffigy", Relevance: None,
		Text: []string{"Summons an Effigy of a targeted player at the player's location (10 second cooldown)", "Effigy links to the target player", "Effigy is immune to damage for 2 seconds after linking to a player", "While linked 50% of damage from Hits taken by the Effigy is also taken by the player as reflected damage", "Effigy can taunt other Enemies to attack it 2 seconds after linking to the player", "Running away from the Effigy will sever the link between itself and the player"},
	},
	{Mod: "MonsterModAstralDaemon", Relevance: None,
		Text: []string{"Spawns hazards that deal damage and apply stacks of Astral Chains when touched, slowing movement speed; stacks are removed by moving", "Periodically unleashes a nova spell around the monster, dealing damage"},
	},
	{Mod: "MonsterModAbyssMeteors", Relevance: Unclassified,
		Unknown: []string{"no description found; the helper's skills (a spawned object and a ground-targeted skill on a 10 second cooldown) carry no stats"}},
	{Mod: "MonsterModLightlessWell", Relevance: None,
		Unknown: []string{"its table name is \"[DNT - UNUSED]\""}},
	{Mod: "MonsterModAbyssalDonut", Relevance: Unclassified,
		Unknown: []string{"no description found; the helper's one skill carries no stats"}},
	{Mod: "MonsterModAbyssalVolcano", Relevance: Unclassified,
		Unknown: []string{"no description found; the helper's mortar projectile deals no damage itself (base_deal_no_damage), so its effect is in something it creates"}},
	{Mod: "MonsterModAbyssalGround", Relevance: Unclassified,
		Unknown: []string{"no description found; the helper monster has no skills"}},
}
