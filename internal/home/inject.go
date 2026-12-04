package home

import (
	"strings"
)

// injectCards replaces the inner HTML of the first .pres__row-container
// inside the element that has id="{blockID}".
func injectCards(body, blockID, cardsHTML string) (string, bool) {
	marker := `id="` + blockID + `"`
	idx := strings.Index(body, marker)
	if idx < 0 {
		return body, false
	}

	rowOpen := `<div class="pres__row-container">`
	rel := strings.Index(body[idx:], rowOpen)
	if rel < 0 {
		return body, false
	}
	openStart := idx + rel
	innerStart := openStart + len(rowOpen)

	depth := 1
	i := innerStart
	for i < len(body) && depth > 0 {
		nextOpen := strings.Index(body[i:], "<div")
		nextClose := strings.Index(body[i:], "</div>")
		if nextClose < 0 {
			return body, false
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			depth++
			abs := i + nextOpen
			gt := strings.Index(body[abs:], ">")
			if gt < 0 {
				return body, false
			}
			i = abs + gt + 1
			continue
		}
		absClose := i + nextClose
		depth--
		if depth == 0 {
			return body[:innerStart] + cardsHTML + body[absClose:], true
		}
		i = absClose + len("</div>")
	}
	return body, false
}
