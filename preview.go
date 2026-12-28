package axolotl

import "fmt"

// Preview returns a UTF-8 excerpt and a help hint. A non-positive limit
// requests the full text. Omit the hint when it is empty.
func Preview(text string, limit int, fullCommand string) (body, hint string) {
	if limit <= 0 || len(text) <= limit {
		return text, ""
	}
	end, count := len(text), 0
	for i := range text {
		if count == limit {
			end = i
		}
		count++
	}
	if end == len(text) {
		return text, ""
	}
	return text[:end] + "…", fmt.Sprintf("Truncated, %d characters total. Run %s", count, fullCommand)
}
