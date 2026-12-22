# Building many short strings: concatenation, interpolation, Int conversion,
# indexing and iterating characters, upper, replace and join.
names = ["ada", "grace", "alan", "edsger", "barbara", "donald", "ken"]
checksum = 0
joined = ""
round_ = 0
while round_ < 800000:
    name = names[round_ % 7]
    tag = name + "#" + str(round_ % 1000)
    label = f"{tag}: {round_ % 97} points"
    quiet = label.upper().replace("POINTS", "pts")
    vowels = 0
    for c in name:
        if c == "a" or c == "e" or c == "i" or c == "o" or c == "u":
            vowels = vowels + 1
    ends = quiet[0] + quiet[len(quiet) - 1]
    joined = "/".join([ends, name, str(vowels)])
    checksum = checksum + len(joined) + len(quiet)
    round_ = round_ + 1
print(checksum, joined)
