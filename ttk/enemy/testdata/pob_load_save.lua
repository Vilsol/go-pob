-- Loads a build through the pinned Path of Building and writes what its SaveDB produces.
-- usage, from PoB's src directory: luajit pob_load_save.lua <in.xml> <out.xml>
local inPath, outPath = arg[1], arg[2]
assert(inPath and outPath, "usage: pob_load_save.lua <in.xml> <out.xml>")

dofile("HeadlessWrapper.lua")

local fh = assert(io.open(inPath, "r"))
local xmlText = fh:read("*a")
fh:close()

loadBuildFromXML(xmlText, "encounters")
runCallback("OnFrame")

local out = assert(io.open(outPath, "w"))
out:write(build:SaveDB("encounters"))
out:close()
