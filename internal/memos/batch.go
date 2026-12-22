package memos

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// NormalizeTag cleans a user-entered tag by trimming whitespace, leading '#', and leading/trailing '/'.
func NormalizeTag(raw string) string {
	t := strings.TrimSpace(raw)
	t = strings.TrimPrefix(t, "#")
	t = strings.Trim(t, "/")
	return strings.TrimSpace(t)
}

// ParseTagInput parses space-, comma-, or newline-separated tags into unique normalized tag paths.
func ParseTagInput(raw string) []string {
	replacer := strings.NewReplacer(",", " ", "，", " ", ";", " ", "；", " ", "\n", " ", "\t", " ")
	fields := strings.Fields(replacer.Replace(raw))
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		t := NormalizeTag(f)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

// AddTagsToContent appends any missing #tags to a memo's Markdown content without duplicating existing ones.
// Returns the updated content and whether any change was made.
func AddTagsToContent(content string, rawTags []string) (string, bool) {
	existing := make(map[string]struct{})
	for _, t := range ExtractTags(Memo{Content: content}) {
		existing[t] = struct{}{}
	}

	var toAdd []string
	seenNew := make(map[string]struct{})
	for _, raw := range rawTags {
		t := NormalizeTag(raw)
		if t == "" {
			continue
		}
		if _, ok := existing[t]; ok {
			continue
		}
		if _, ok := seenNew[t]; ok {
			continue
		}
		seenNew[t] = struct{}{}
		toAdd = append(toAdd, "#"+t)
	}
	if len(toAdd) == 0 {
		return content, false
	}

	suffix := strings.Join(toAdd, " ")
	trimmedRight := strings.TrimRight(content, " \t\r\n")
	if trimmedRight == "" {
		return suffix, true
	}

	// If the last line consists solely of #tags, append onto that line; otherwise add a new line.
	lines := strings.Split(trimmedRight, "\n")
	lastLine := strings.TrimSpace(lines[len(lines)-1])
	if isTagOnlyLine(lastLine) {
		lines[len(lines)-1] = strings.TrimRight(lines[len(lines)-1], " \t") + " " + suffix
		return strings.Join(lines, "\n"), true
	}
	return trimmedRight + "\n" + suffix, true
}

func isTagOnlyLine(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		if !strings.HasPrefix(f, "#") || len(f) < 2 {
			return false
		}
	}
	return true
}

var inlineCodePattern = regexp.MustCompile("`+[^`]*`+")

// mutateContentTagsOutsideCode walks Markdown content line-by-line, skipping fenced code blocks
// and inline code spans, and rewrites hashtags via transform(tag) -> (replacementTag, keep).
func mutateContentTagsOutsideCode(content string, transform func(tag string) (newTag string, keep bool, changed bool)) (string, bool) {
	lines := strings.Split(content, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	anyChanged := false

	outLines := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			if ch, n := detectFence(trimmed); n >= 3 {
				inFence = true
				fenceChar = ch
				fenceLen = n
				outLines = append(outLines, line)
				continue
			}
		} else {
			if isClosingFence(trimmed, fenceChar, fenceLen) {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			outLines = append(outLines, line)
			continue
		}

		origTagOnly := isTagOnlyLine(trimmed)
		newLine, lineChanged := mutateLineOutsideInlineCode(line, transform)
		if lineChanged {
			anyChanged = true
			// Collapse excess internal spaces left by removed tags while preserving leading indentation.
			newLine = cleanSpacesAfterTagEdit(newLine)
			// If a tag-only line became empty after removal, drop the empty line cleanly.
			if origTagOnly && strings.TrimSpace(newLine) == "" {
				continue
			}
		}
		outLines = append(outLines, newLine)
	}

	if !anyChanged {
		return content, false
	}
	res := strings.TrimRight(strings.Join(outLines, "\n"), " \t\n")
	return res, true
}

func detectFence(trimmed string) (byte, int) {
	if len(trimmed) < 3 {
		return 0, 0
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n >= 3 {
		return ch, n
	}
	return 0, 0
}

func isClosingFence(trimmed string, ch byte, minLen int) bool {
	if len(trimmed) < minLen || trimmed[0] != ch {
		return false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= minLen && strings.TrimSpace(trimmed[n:]) == ""
}

func mutateLineOutsideInlineCode(line string, transform func(tag string) (string, bool, bool)) (string, bool) {
	codeSpans := inlineCodePattern.FindAllStringIndex(line, -1)
	if len(codeSpans) == 0 {
		return mutatePlainSegment(line, transform)
	}
	var sb strings.Builder
	pos := 0
	changed := false
	for _, sp := range codeSpans {
		if sp[0] > pos {
			seg, ch := mutatePlainSegment(line[pos:sp[0]], transform)
			sb.WriteString(seg)
			if ch {
				changed = true
			}
		}
		sb.WriteString(line[sp[0]:sp[1]])
		pos = sp[1]
	}
	if pos < len(line) {
		seg, ch := mutatePlainSegment(line[pos:], transform)
		sb.WriteString(seg)
		if ch {
			changed = true
		}
	}
	return sb.String(), changed
}

func mutatePlainSegment(seg string, transform func(tag string) (string, bool, bool)) (string, bool) {
	matches := tagPattern.FindAllStringSubmatchIndex(seg, -1)
	if len(matches) == 0 {
		return seg, false
	}
	var sb strings.Builder
	pos := 0
	changed := false
	for _, m := range matches {
		fullStart, fullEnd := m[0], m[1]
		tagStart, tagEnd := m[2], m[3]
		// Prefix before '#' (either empty or leading whitespace)
		hashPos := tagStart - 1
		tagName := seg[tagStart:tagEnd]
		newTag, keep, ch := transform(tagName)
		if !ch {
			continue
		}
		changed = true
		sb.WriteString(seg[pos:fullStart])
		if keep {
			sb.WriteString(seg[fullStart:hashPos])
			sb.WriteByte('#')
			sb.WriteString(newTag)
		} else {
			// When removing the tag, keep any leading whitespace only if there's non-space before it;
			// cleanSpacesAfterTagEdit will normalize double spaces.
			if fullStart < hashPos && fullStart > 0 {
				sb.WriteString(seg[fullStart:hashPos])
			}
		}
		pos = fullEnd
	}
	if !changed {
		return seg, false
	}
	sb.WriteString(seg[pos:])
	return sb.String(), true
}

func cleanSpacesAfterTagEdit(line string) string {
	// Preserve leading indentation (e.g. list items), collapse repeated spaces in body, trim trailing spaces.
	leadingLen := 0
	for leadingLen < len(line) && (line[leadingLen] == ' ' || line[leadingLen] == '\t') {
		leadingLen++
	}
	lead := line[:leadingLen]
	rest := line[leadingLen:]
	for strings.Contains(rest, "  ") {
		rest = strings.ReplaceAll(rest, "  ", " ")
	}
	rest = strings.TrimRight(rest, " \t")
	if rest == "" {
		return ""
	}
	return lead + rest
}

// RemoveTagFromContent removes #targetTag from content (outside code blocks).
// If includeChildren is true, also removes nested tags with prefix "targetTag/".
func RemoveTagFromContent(content string, rawTag string, includeChildren bool) (string, bool) {
	target := NormalizeTag(rawTag)
	if target == "" {
		return content, false
	}
	prefix := target + "/"
	return mutateContentTagsOutsideCode(content, func(tag string) (string, bool, bool) {
		if tag == target || (includeChildren && strings.HasPrefix(tag, prefix)) {
			return "", false, true
		}
		return tag, true, false
	})
}

// ReplaceTagInContent renames #oldTag to #newTag (outside code blocks).
// If includeChildren is true, nested tags like #oldTag/sub become #newTag/sub.
// If the memo already contains the resulting target tag, the duplicate occurrence is removed cleanly.
func ReplaceTagInContent(content string, rawOldTag, rawNewTag string, includeChildren bool) (string, bool) {
	oldTag := NormalizeTag(rawOldTag)
	newTag := NormalizeTag(rawNewTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return content, false
	}
	existing := make(map[string]struct{})
	for _, t := range ExtractTags(Memo{Content: content}) {
		existing[t] = struct{}{}
	}
	emitted := make(map[string]struct{})
	oldPrefix := oldTag + "/"

	return mutateContentTagsOutsideCode(content, func(tag string) (string, bool, bool) {
		var target string
		if tag == oldTag {
			target = newTag
		} else if includeChildren && strings.HasPrefix(tag, oldPrefix) {
			target = newTag + "/" + strings.TrimPrefix(tag, oldPrefix)
		} else {
			return tag, true, false
		}
		// Avoid creating duplicate #newTag if memo already has it or we already emitted it.
		if _, has := existing[target]; has {
			return "", false, true
		}
		if _, seen := emitted[target]; seen {
			return "", false, true
		}
		emitted[target] = struct{}{}
		return target, true, true
	})
}

// FormatMemosAsMarkdown exports a slice of memos into a single well-structured Markdown document.
func FormatMemosAsMarkdown(items []Memo) string {
	var sb strings.Builder
	sb.WriteString("# ReMemos 批量导出\n\n")
	sb.WriteString(fmt.Sprintf("- 导出时间：%s\n", time.Now().Local().Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("- 笔记数量：%d 条\n\n", len(items)))

	for i, m := range items {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("---\n\n")
		ts := "未知时间"
		if !m.Timestamp().IsZero() {
			ts = m.Timestamp().Local().Format("2006-01-02 15:04:05")
		}
		sb.WriteString(fmt.Sprintf("## %d. %s\n\n", i+1, ts))

		var meta []string
		switch m.Visibility {
		case VisibilityPublic:
			meta = append(meta, "可见性：所有人可见")
		case VisibilityProtected:
			meta = append(meta, "可见性：登录用户可见")
		default:
			meta = append(meta, "可见性：仅自己")
		}
		if m.Pinned {
			meta = append(meta, "已置顶")
		}
		if m.State == StateArchived {
			meta = append(meta, "已归档")
		}
		if tags := ExtractTags(m); len(tags) > 0 {
			formatted := make([]string, len(tags))
			for j, t := range tags {
				formatted[j] = "#" + t
			}
			meta = append(meta, "标签："+strings.Join(formatted, " "))
		}
		if len(meta) > 0 {
			sb.WriteString("> " + strings.Join(meta, " · ") + "\n\n")
		}

		sb.WriteString(strings.TrimSpace(m.Content))
		sb.WriteString("\n")

		if len(m.Attachments) > 0 {
			sb.WriteString("\n附件：\n")
			for _, att := range m.Attachments {
				name := att.Filename
				if name == "" {
					name = att.Name
				}
				if att.ExternalLink != "" {
					sb.WriteString(fmt.Sprintf("- [%s](%s)\n", name, att.ExternalLink))
				} else {
					sb.WriteString(fmt.Sprintf("- %s\n", name))
				}
			}
		}
	}
	return sb.String()
}
