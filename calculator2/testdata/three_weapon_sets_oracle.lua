-- Loads a build on its third weapon set, runs a frame, and writes what PoB-PoE2 calculates and saves: the weapon set
-- in use, each socket group's sets and label, a few outputs, the weapon set point counts and warnings, and the build
-- as SaveDB writes it.
-- usage: three_weapon_sets_oracle.lua <out.json> <saved.xml> <build.xml>
local outPath, savedPath, xmlPath = arg[1], arg[2], arg[3]
assert(outPath and savedPath and xmlPath, "usage: three_weapon_sets_oracle.lua <out.json> <saved.xml> <build.xml>")

dofile("HeadlessWrapper.lua")

local fh = assert(io.open(xmlPath, "r"))
local xmlText = fh:read("*a")
fh:close()
loadBuildFromXML(xmlText, "three_weapon_sets")

local build = __mainObject__.main.modes.BUILD
build.buildFlag = true
runCallback("OnFrame")

local env = build.calcsTab.mainEnv
local output = build.calcsTab.mainOutput
local groups = {}
for i, socketGroup in ipairs(build.skillsTab.socketGroupList) do
	groups[i] = string.format('{"set1":%s,"set2":%s,"set3":%s,"label":"%s"}', tostring(socketGroup.set1 == true), tostring(socketGroup.set2 == true),
		tostring(socketGroup.set3 == true), build.skillsTab:GetSocketGroupWeaponSetLabel(socketGroup))
end
local outputs = {}
for _, key in ipairs({ "Life", "Mana", "EnergyShield", "AverageHit", "TotalDPS" }) do
	outputs[#outputs + 1] = string.format('"%s":%.10g', key, output[key] or 0)
end
local used, _, _, _, ws1, ws2, ws3 = build.spec:CountAllocNodes()
local warnings = {}
for _, line in ipairs(build.controls.warnings.lines) do
	if line:lower():find("weapon set", 1, true) then
		warnings[#warnings + 1] = string.format("%q", line)
	end
end
local out = assert(io.open(outPath, "w"))
out:write(string.format('{"weaponSet":%d,"weaponSetCount":%d,"mainSkill":"%s","groups":[%s],"outputs":{%s},"points":[%d,%d,%d,%d],"warnings":[%s]}\n',
	env.weaponSet, build.itemsTab:GetWeaponSetCount(), env.player.mainSkill.activeEffect.grantedEffect.id, table.concat(groups, ","),
	table.concat(outputs, ","), used, ws1, ws2, ws3, table.concat(warnings, ",")))
out:close()
local saved = assert(io.open(savedPath, "w"))
saved:write(build:SaveDB("three_weapon_sets"))
saved:close()
