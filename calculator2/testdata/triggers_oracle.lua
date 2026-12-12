-- Runs calcs.triggers on constructed actors and writes what it leaves behind, one JSON row per case.
-- Each case is a set of skills, their socket groups and the cached calculations of the skills that can
-- trigger them, so no build is loaded and no source skill is calculated.
-- usage: triggers_oracle.lua <out.json> <cases.json>
local outPath, casesPath = arg[1], arg[2]
assert(outPath and casesPath, "usage: triggers_oracle.lua <out.json> <cases.json>")

dofile("HeadlessWrapper.lua")
local calcs = LoadModule("Modules/Calcs")
local dkjson = require("dkjson")
-- Every source a case can pick carries its cached calculation
calcs.buildActiveSkill = function(env, mode, skill)
	error("no cached calculation for " .. cacheSkillUUID(skill, env))
end

local fh = assert(io.open(casesPath, "r"))
local cases = assert(dkjson.decode(fh:read("*a")))
fh:close()

-- Marks a table to encode as an array even when empty
local ARRAY = { }

local function encodeString(s)
	return '"' .. s:gsub('[%c"\\\128-\255]', function(c)
		local map = { ['"'] = '\\"', ["\\"] = "\\\\", ["\n"] = "\\n", ["\t"] = "\\t", ["\r"] = "\\r" }
		return map[c] or string.format("\\u%04x", c:byte())
	end) .. '"'
end
local function encode(v)
	local t = type(v)
	if t == "number" then
		if v ~= v or v == math.huge or v == -math.huge then
			return '"' .. tostring(v) .. '"'
		end
		return string.format("%.17g", v)
	elseif t == "string" then
		return encodeString(v)
	elseif t == "boolean" then
		return tostring(v)
	elseif t == "table" then
		if #v > 0 or next(v) == nil and getmetatable(v) == ARRAY then
			local parts = { }
			for _, x in ipairs(v) do
				table.insert(parts, encode(x))
			end
			return "[" .. table.concat(parts, ",") .. "]"
		end
		local keys = { }
		for k in pairs(v) do
			table.insert(keys, k)
		end
		table.sort(keys)
		local parts = { }
		for _, k in ipairs(keys) do
			table.insert(parts, encodeString(k) .. ":" .. encode(v[k]))
		end
		return "{" .. table.concat(parts, ",") .. "}"
	end
	return "null"
end

local function newModList(class, mods)
	local list = new(class)
	list = list[class](list)
	for _, m in ipairs(mods or { }) do
		if m.list then
			list:NewMod(m.name, "LIST", { mod = modLib.createMod(m.list.name, m.list.type, m.list.value) }, m.source or "Test")
		else
			list:NewMod(m.name, m.type, m.value, m.source or "Test")
		end
	end
	return list
end

local function copy(t)
	local out = { }
	for k, v in pairs(t or { }) do
		out[k] = v
	end
	return out
end

local rows = { }
for _, c in ipairs(cases) do
	local gems = { }
	for key, g in pairs(c.gems or { }) do
		gems[key] = { triggered = g.triggered, triggerChance = g.triggerChance }
	end
	local groups, groupList = { }, { }
	for _, g in ipairs(c.groups or { }) do
		local group = { slot = g.slot, usingSkillSet = g.usingSkillSet, gemList = { } }
		for _, key in ipairs(g.gems) do
			table.insert(group.gemList, gems[key])
		end
		groups[g.key] = group
		table.insert(groupList, group)
	end
	local env = {
		mode = c.mode or "MAIN",
		weaponSet = c.weaponSet or 1,
		configInput = copy(c.config),
		modDB = newModList("ModDB", c.modDB),
		build = { skillsTab = { socketGroupList = groupList } },
	}
	local player = {
		output = copy(c.output),
		breakdown = c.breakdown and { } or nil,
		weaponData1 = { type = c.weapon1 },
		weaponData2 = { type = c.weapon2 },
		activeSkillList = { },
	}
	env.player = player
	local skills = { }
	for _, s in ipairs(c.skills) do
		local skillTypes = { }
		for _, name in ipairs(s.types or { }) do
			skillTypes[assert(SkillType[name], name)] = true
		end
		local skill = {
			activeEffect = {
				grantedEffect = { id = s.id, name = s.name, castTime = s.castTime },
				srcInstance = gems[s.gem],
				statSet = { skillFlags = copy(s.flags), statSet = s.statSetLabel and { label = s.statSetLabel } },
			},
			skillTypes = skillTypes,
			skillData = copy(s.skillData),
			skillModList = newModList("ModList", s.mods),
			skillCfg = { },
			socketGroup = groups[s.group],
			effectList = { },
		}
		for _, key in ipairs(s.effects or { }) do
			table.insert(skill.effectList, { srcInstance = gems[key] })
		end
		if s.triggeredBy then
			skill.triggeredBy = { grantedEffect = { id = s.triggeredBy.id, name = s.triggeredBy.name }, srcInstance = gems[s.triggeredBy.gem] }
		end
		skills[s.key] = skill
		table.insert(player.activeSkillList, skill)
	end
	player.mainSkill = skills[c.main]
	if c.limited then
		env.limitedSkills = { }
		for _, key in ipairs(c.limited) do
			env.limitedSkills[cacheSkillUUID(skills[key], env)] = true
		end
	end
	wipeTable(GlobalCache.cachedData[env.mode])
	for _, s in ipairs(c.skills) do
		local cached = s.cached
		if cached then
			local output = copy(cached.output)
			output.MainHand = cached.mainHand and copy(cached.mainHand)
			output.OffHand = cached.offHand and copy(cached.offHand)
			GlobalCache.cachedData[env.mode][cacheSkillUUID(skills[s.key], env)] = {
				Speed = cached.Speed,
				HitSpeed = cached.HitSpeed,
				HitChance = cached.HitChance,
				CritChance = cached.CritChance,
				ActiveSkill = { skillModList = newModList("ModList", cached.mods), skillCfg = { }, skillData = copy(skills[s.key].skillData) },
				Env = { player = { output = output, mainSkill = { skillData = copy(cached.mainSkillData) } } },
			}
		end
	end

	local main = player.mainSkill
	local modCount = #main.skillModList
	calcs.triggers(env, player)

	local added = { }
	for i = modCount + 1, #main.skillModList do
		local m = main.skillModList[i]
		table.insert(added, { name = m.name, type = m.type, value = m.value, source = m.source })
	end
	local skillData = { }
	for _, key in ipairs({ "triggered", "triggerRate", "triggerSourceUUID", "triggerOverlapsDuration", "ignoresTickRate" }) do
		skillData[key] = main.skillData[key]
	end
	local breakdown = { }
	for key, lines in pairs(player.breakdown or { }) do
		breakdown[key] = setmetatable(copy(lines), ARRAY)
	end
	table.insert(rows, { name = c.name, output = player.output, skillData = skillData, addedMods = setmetatable(added, ARRAY), breakdown = breakdown })
end

local out = assert(io.open(outPath, "w"))
for _, row in ipairs(rows) do
	out:write(encode(row), "\n")
end
out:close()
