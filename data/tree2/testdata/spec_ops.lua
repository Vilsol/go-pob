-- Prints PoB-PoE2's allocated nodes (id:allocMode) and attribute overrides for a build, after loading it and after
-- each operation: "dealloc:<id>" is spec:DeallocNode, "alloc<mode>:<id>" is spec:AllocNode with spec.allocMode = mode,
-- "depends:<id>" prints the node's depends.
-- usage (from the PoB-PoE2 src directory, with its LUA_PATH): luajit spec_ops.lua <build.xml> [op...]
local path = assert(arg[1], "usage: spec_ops.lua <build.xml> [op...]")
local ops = { select(2, unpack(arg)) }
dofile("HeadlessWrapper.lua")
local f = assert(io.open(path, "r"))
loadBuildFromXML(f:read("*a"), "spec_ops")
f:close()
local spec = build.spec

local function dump(tag)
	local ids = { }
	for id in pairs(spec.allocNodes) do
		ids[#ids + 1] = id
	end
	table.sort(ids)
	local alloc = { }
	for i, id in ipairs(ids) do
		alloc[i] = id .. ":" .. (spec.allocNodes[id].allocMode or 0)
	end
	local overrides = { }
	for id, node in pairs(spec.hashOverrides) do
		overrides[#overrides + 1] = id .. "=" .. tostring(node.dn)
	end
	table.sort(overrides)
	print(tag .. " alloc " .. table.concat(alloc, ","))
	print(tag .. " overrides " .. table.concat(overrides, ","))
end

dump("loaded")
for _, opArg in ipairs(ops) do
	local op, mode, id = opArg:match("^(%a+)(%d*):(%d+)$")
	local node = spec.nodes[tonumber(id)]
	local ok, err = pcall(function()
		if op == "depends" then
			local ids = { }
			for _, dep in ipairs(node.depends) do
				ids[#ids + 1] = dep.id
			end
			table.sort(ids)
			print(opArg .. " " .. table.concat(ids, ","))
		elseif op == "dealloc" then
			spec:DeallocNode(node)
		elseif op == "alloc" then
			spec.allocMode = tonumber(mode)
			spec:AllocNode(node)
			spec.allocMode = 0
		end
	end)
	if not ok then
		print(opArg .. " error " .. tostring(err))
	end
	dump(opArg)
end
