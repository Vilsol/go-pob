-- Writes jewel_radius.txt: PoB-PoE2's data.jewelRadius, data.maxJewelRadius and every socket's and keystone's
-- nodesInRadius, per tree version, after main:LoadTree.
-- usage (from the PoB-PoE2 src directory, with its LUA_PATH): luajit jewel_radius.lua <out.txt>
local out = assert(arg[1], "usage: jewel_radius.lua <out.txt>")
dofile("HeadlessWrapper.lua")

local function sortedIds(t)
	local ids = { }
	for id in pairs(t) do
		ids[#ids + 1] = id
	end
	table.sort(ids, function(a, b)
		if type(a) == type(b) then
			return a < b
		end
		return type(a) == "number"
	end)
	return ids
end

local f = assert(io.open(out, "w"))
for _, version in ipairs({ "0_5", "1_0" }) do
	local tree = main:LoadTree(version)
	f:write(string.format("tree %s %.17g\n", version, data.maxJewelRadius))
	for i, r in ipairs(data.jewelRadius) do
		f:write(string.format("radius %d %.17g %.17g %.17g %.17g %s\n", i, r.inner, r.outer, r.innerSquared, r.outerSquared, tostring(r.increased == true)))
	end
	local centres = { }
	for id, node in pairs(tree.sockets) do
		centres[id] = node
	end
	for _, node in pairs(tree.keystoneMap) do
		centres[node.id] = node
	end
	for _, id in ipairs(sortedIds(centres)) do
		local radius = centres[id].nodesInRadius
		if radius then
			for ri = 1, #data.jewelRadius do
				local ids = sortedIds(radius[ri])
				for i, v in ipairs(ids) do
					ids[i] = tostring(v)
				end
				f:write("node ", tostring(id), " ", ri, " ", table.concat(ids, ","), "\n")
			end
		end
	end
end
f:close()
