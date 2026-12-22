// Building many short strings: concatenation, formatting, integer conversion,
// indexing and iterating characters, upper, replace and join.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

func main() {
	names := []string{"ada", "grace", "alan", "edsger", "barbara", "donald", "ken"}
	checksum := 0
	joined := ""
	round := 0
	for round < 800000 {
		name := names[round%7]
		tag := name + "#" + strconv.Itoa(round%1000)
		label := tag + ": " + strconv.Itoa(round%97) + " points"
		quiet := strings.ReplaceAll(strings.ToUpper(label), "POINTS", "pts")
		vowels := 0
		for _, c := range name {
			if c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u' {
				vowels = vowels + 1
			}
		}
		ends := string(quiet[0]) + string(quiet[len(quiet)-1])
		joined = strings.Join([]string{ends, name, strconv.Itoa(vowels)}, "/")
		checksum = checksum + len(joined) + len(quiet)
		round = round + 1
	}
	fmt.Println(checksum, joined)
}
