-- Building many short strings: concatenation, formatting, number conversion,
-- indexing and iterating characters, upper, replace and concat.
local names = {"ada", "grace", "alan", "edsger", "barbara", "donald", "ken"}
local checksum = 0
local joined = ""
local round = 0
while round < 800000 do
    local name = names[round % 7 + 1]
    local tag = name .. "#" .. tostring(round % 1000)
    local label = tag .. ": " .. tostring(round % 97) .. " points"
    local quiet = string.gsub(string.upper(label), "POINTS", "pts")
    local vowels = 0
    for i = 1, #name do
        local c = string.sub(name, i, i)
        if c == "a" or c == "e" or c == "i" or c == "o" or c == "u" then
            vowels = vowels + 1
        end
    end
    local ends = string.sub(quiet, 1, 1) .. string.sub(quiet, -1)
    joined = table.concat({ends, name, tostring(vowels)}, "/")
    checksum = checksum + #joined + #quiet
    round = round + 1
end
print(checksum .. " " .. joined)
