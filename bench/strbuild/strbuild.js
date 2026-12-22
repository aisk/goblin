// Building many short strings: concatenation, interpolation, Int conversion,
// indexing and iterating characters, upper, replace and join.
const names = ["ada", "grace", "alan", "edsger", "barbara", "donald", "ken"];
let checksum = 0;
let joined = "";
let round = 0;
while (round < 800000) {
    const name = names[round % 7];
    const tag = name + "#" + String(round % 1000);
    const label = `${tag}: ${round % 97} points`;
    const quiet = label.toUpperCase().replaceAll("POINTS", "pts");
    let vowels = 0;
    for (const c of name) {
        if (c === "a" || c === "e" || c === "i" || c === "o" || c === "u") {
            vowels = vowels + 1;
        }
    }
    const ends = quiet[0] + quiet[quiet.length - 1];
    joined = [ends, name, String(vowels)].join("/");
    checksum = checksum + joined.length + quiet.length;
    round = round + 1;
}
console.log(checksum, joined);
