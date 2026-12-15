package home

import (
	"strings"
)

// injectCards replaces the inner HTML of the first .pres__row-container
// inside the element that has id="{blockID}".
func injectCards(body, blockID, cardsHTML string) (string, bool) {
	blockStart, blockEnd, ok := findBlockBounds(body, blockID)
	if !ok {
		return body, false
	}

	_, innerStart, ok := findRowContainer(body, blockStart, blockEnd)
	if !ok {
		return body, false
	}

	closeStart, ok := findDivClose(body, innerStart)
	if !ok || closeStart > blockEnd {
		return body, false
	}
	return body[:innerStart] + cardsHTML + body[closeStart:], true
}

func clearTileRows(body, blockID string) (string, bool) {
	blockStart, blockEnd, ok := findBlockBounds(body, blockID)
	if !ok {
		return body, false
	}

	type rowBounds struct {
		innerStart int
		closeStart int
	}
	var rows []rowBounds
	start := blockStart
	for start < blockEnd {
		_, innerStart, ok := findRowContainer(body, start, blockEnd)
		if !ok {
			break
		}
		closeStart, ok := findDivClose(body, innerStart)
		if !ok || closeStart > blockEnd {
			return body, false
		}
		rows = append(rows, rowBounds{innerStart: innerStart, closeStart: closeStart})
		start = closeStart + len("</div>")
	}
	if len(rows) == 0 {
		return body, false
	}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		body = body[:row.innerStart] + body[row.closeStart:]
	}
	return body, true
}

func findBlockBounds(body, blockID string) (contentStart, contentEnd int, ok bool) {
	idx := strings.Index(body, `id="`+blockID+`"`)
	if idx < 0 {
		return 0, 0, false
	}
	openStart := strings.LastIndex(body[:idx], "<div")
	if openStart < 0 {
		return 0, 0, false
	}
	tagEnd := strings.IndexByte(body[openStart:], '>')
	if tagEnd < 0 {
		return 0, 0, false
	}
	tagEnd += openStart
	if tagEnd < idx {
		return 0, 0, false
	}
	contentStart = tagEnd + 1
	contentEnd, ok = findDivClose(body, contentStart)
	return contentStart, contentEnd, ok
}

func findDivClose(body string, contentStart int) (int, bool) {
	depth := 1
	for i := contentStart; i < len(body); {
		nextOpen := strings.Index(body[i:], "<div")
		nextClose := strings.Index(body[i:], "</div>")
		if nextClose < 0 {
			return 0, false
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			openStart := i + nextOpen
			tagEnd := strings.IndexByte(body[openStart:], '>')
			if tagEnd < 0 {
				return 0, false
			}
			depth++
			i = openStart + tagEnd + 1
			continue
		}
		closeStart := i + nextClose
		depth--
		if depth == 0 {
			return closeStart, true
		}
		i = closeStart + len("</div>")
	}
	return 0, false
}

func findRowContainer(body string, start, end int) (rowStart, innerStart int, ok bool) {
	for start < end {
		rel := strings.Index(body[start:end], "<div")
		if rel < 0 {
			return 0, 0, false
		}
		rowStart = start + rel
		openStart := rowStart
		tagEnd := strings.IndexByte(body[openStart:], '>')
		if tagEnd < 0 {
			return 0, 0, false
		}
		tagEnd += openStart
		openTag := body[openStart : tagEnd+1]
		if hasClass(openTag, "pres__row-container") {
			return rowStart, tagEnd + 1, true
		}
		start = tagEnd + 1
	}
	return 0, 0, false
}

func hasClass(openTag, className string) bool {
	attrStart := strings.Index(openTag, " class=")
	if attrStart < 0 {
		return false
	}
	valueStart := attrStart + len(" class=")
	if valueStart >= len(openTag) || (openTag[valueStart] != '"' && openTag[valueStart] != '\'') {
		return false
	}
	quote := openTag[valueStart]
	valueStart++
	valueEnd := strings.IndexByte(openTag[valueStart:], quote)
	if valueEnd < 0 {
		return false
	}
	for _, class := range strings.Fields(openTag[valueStart : valueStart+valueEnd]) {
		if class == className {
			return true
		}
	}
	return false
}
