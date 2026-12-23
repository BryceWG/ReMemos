package memos

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Visibility matches Memos 26.10+ memo visibility enums.
type Visibility string

const (
	VisibilityPrivate   Visibility = "PRIVATE"
	VisibilityProtected Visibility = "PROTECTED"
	VisibilityPublic    Visibility = "PUBLIC"
)

// State matches Memos 26.10+ memo lifecycle state.
type State string

const (
	StateNormal   State = "NORMAL"
	StateArchived State = "ARCHIVED"
)

// Attachment represents a file or image attached to a memo.
type Attachment struct {
	Name         string    `json:"name"`
	Filename     string    `json:"filename"`
	Type         string    `json:"type"`
	Size         string    `json:"size,omitempty"`
	ExternalLink string    `json:"externalLink,omitempty"`
	Memo         string    `json:"memo,omitempty"`
	CreateTime   time.Time `json:"createTime,omitempty"`
}

// IsImage reports whether the attachment is a renderable image.
func (a Attachment) IsImage() bool {
	return strings.HasPrefix(strings.ToLower(a.Type), "image/")
}

// IsVideo reports whether the attachment is a video file by MIME type or common extension.
func (a Attachment) IsVideo() bool {
	if strings.HasPrefix(strings.ToLower(a.Type), "video/") {
		return true
	}
	lower := strings.ToLower(a.Filename)
	for _, ext := range []string{".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi", ".ogv", ".wmv", ".flv"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// SizeBytes parses the attachment's decimal byte size string, returning 0 if unset or invalid.
func (a Attachment) SizeBytes() int64 {
	s := strings.TrimSpace(a.Size)
	if s == "" {
		return 0
	}
	var n int64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// Memo represents a single Memos entry returned by /api/memos.
type Memo struct {
	Name         string       `json:"name"` // e.g. "memos/abc123"
	State        State        `json:"state"`
	Creator      string       `json:"creator,omitempty"`
	CreateTime   time.Time    `json:"createTime"`
	UpdateTime   time.Time    `json:"updateTime"`
	DisplayTime  time.Time    `json:"displayTime"`
	Content      string       `json:"content"`
	Visibility   Visibility   `json:"visibility"`
	Tags         []string     `json:"tags,omitempty"`
	Pinned       bool         `json:"pinned"`
	Parent       string       `json:"parent,omitempty"`
	CommentCount int          `json:"commentCount,omitempty"`
	Attachments  []Attachment `json:"attachments,omitempty"`
}

// ID returns the trailing identifier after "memos/".
func (m Memo) ID() string {
	return strings.TrimPrefix(m.Name, "memos/")
}

// Timestamp returns DisplayTime if set, falling back to CreateTime.
func (m Memo) Timestamp() time.Time {
	if !m.DisplayTime.IsZero() {
		return m.DisplayTime
	}
	return m.CreateTime
}

// User represents the authenticated Memos user profile.
type User struct {
	Name        string `json:"name"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	AvatarURL   string `json:"avatarUrl"`
	Role        string `json:"role"`
}

// UserStats matches GET /api/users/{user}:getStats.
type UserStats struct {
	Name                  string         `json:"name"`
	MemoDisplayTimestamps []time.Time    `json:"memoDisplayTimestamps"`
	TagCount              map[string]int `json:"tagCount"`
	PinnedMemos           []string       `json:"pinnedMemos"`
	TotalMemoCount        int            `json:"totalMemoCount"`
}

// ListMemosResponse matches the paginated response from GET /api/memos.
type ListMemosResponse struct {
	Memos         []Memo `json:"memos"`
	NextPageToken string `json:"nextPageToken"`
}

// ListAttachmentsResponse matches GET /api/attachments.
type ListAttachmentsResponse struct {
	Attachments   []Attachment `json:"attachments"`
	NextPageToken string       `json:"nextPageToken"`
}

// ListMemosOptions specifies filters and pagination when listing memos.
type ListMemosOptions struct {
	PageSize           int
	PageToken          string
	State              State
	Tag                string
	Search             string
	Date               string // YYYY-MM-DD local date filter
	PinnedOnly         bool
	HasIncompleteTasks bool
	HasAttachments     bool
}

// CreateMemoRequest is the payload for POST /api/memos.
type CreateMemoRequest struct {
	Content     string       `json:"content"`
	Visibility  Visibility   `json:"visibility"`
	Pinned      bool         `json:"pinned,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// UpdateMemoRequest is the payload for PATCH /api/memos/{id}.
type UpdateMemoRequest struct {
	Content    *string     `json:"content,omitempty"`
	Visibility *Visibility `json:"visibility,omitempty"`
	Pinned     *bool       `json:"pinned,omitempty"`
	State      *State      `json:"state,omitempty"`
}

// UploadAttachmentRequest is the JSON payload for POST /api/attachments.
type UploadAttachmentRequest struct {
	Filename string `json:"filename"`
	Type     string `json:"type"`
	Content  string `json:"content"` // base64-encoded bytes
	Memo     string `json:"memo,omitempty"`
}

// TagCount pairs a tag name with the number of memos using it.
type TagCount struct {
	Tag   string
	Count int
}

// TagNode represents one node in a hierarchical multi-level tag tree (split by '/').
type TagNode struct {
	Segment  string     // Display label at this level, e.g. "文章"
	FullPath string     // Full tag path, e.g. "个人/文章"
	Count    int        // Direct count on this exact tag
	Depth    int        // 0 = root, 1 = child, 2 = grandchild...
	Children []*TagNode // Sorted child nodes
}

// BuildTagTree constructs a nested multi-level tag tree from flat slash-separated tag counts.
func BuildTagTree(counts map[string]int) []*TagNode {
	if len(counts) == 0 {
		return nil
	}
	roots := make(map[string]*TagNode)
	for rawTag, cnt := range counts {
		tag := strings.Trim(strings.TrimPrefix(strings.TrimSpace(rawTag), "#"), "/")
		if tag == "" {
			continue
		}
		parts := strings.Split(tag, "/")
		var parent *TagNode
		curPath := ""
		for depth, seg := range parts {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}
			if curPath == "" {
				curPath = seg
			} else {
				curPath += "/" + seg
			}
			var node *TagNode
			if parent == nil {
				node = roots[seg]
				if node == nil {
					node = &TagNode{Segment: seg, FullPath: curPath, Depth: depth}
					roots[seg] = node
				}
			} else {
				for _, ch := range parent.Children {
					if ch.Segment == seg {
						node = ch
						break
					}
				}
				if node == nil {
					node = &TagNode{Segment: seg, FullPath: curPath, Depth: depth}
					parent.Children = append(parent.Children, node)
				}
			}
			if depth == len(parts)-1 {
				node.Count = cnt
			}
			parent = node
		}
	}

	out := make([]*TagNode, 0, len(roots))
	for _, r := range roots {
		sortTagTree(r)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalCount() != out[j].TotalCount() {
			return out[i].TotalCount() > out[j].TotalCount()
		}
		return out[i].Segment < out[j].Segment
	})
	return out
}

// TotalCount returns this node's direct count, or the sum of descendant counts if direct is 0.
func (n *TagNode) TotalCount() int {
	if n.Count > 0 {
		return n.Count
	}
	total := 0
	for _, ch := range n.Children {
		total += ch.TotalCount()
	}
	return total
}

func sortTagTree(n *TagNode) {
	for _, ch := range n.Children {
		sortTagTree(ch)
	}
	sort.Slice(n.Children, func(i, j int) bool {
		if n.Children[i].TotalCount() != n.Children[j].TotalCount() {
			return n.Children[i].TotalCount() > n.Children[j].TotalCount()
		}
		return n.Children[i].Segment < n.Children[j].Segment
	})
}

var tagPattern = regexp.MustCompile(`(?:^|\s)#([^\s#.,!?;:()\[\]{}"'<>]+)`)

// ExtractTags extracts unique hashtags from a memo's explicit Tags slice or markdown content.
func ExtractTags(m Memo) []string {
	seen := make(map[string]struct{}, len(m.Tags))
	out := make([]string, 0, len(m.Tags))
	for _, t := range m.Tags {
		t = strings.TrimPrefix(strings.TrimSpace(t), "#")
		if t == "" {
			continue
		}
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	for _, match := range tagPattern.FindAllStringSubmatch(m.Content, -1) {
		if len(match) < 2 {
			continue
		}
		t := strings.TrimSpace(match[1])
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

// AggregateTagMap counts tag frequencies across memos into a map.
func AggregateTagMap(items []Memo) map[string]int {
	counts := make(map[string]int)
	for _, m := range items {
		for _, t := range ExtractTags(m) {
			counts[t]++
		}
	}
	return counts
}

// AggregateTags counts tag frequencies across memos, sorted by frequency desc then name asc.
func AggregateTags(items []Memo) []TagCount {
	counts := AggregateTagMap(items)
	res := make([]TagCount, 0, len(counts))
	for t, c := range counts {
		res = append(res, TagCount{Tag: t, Count: c})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Count != res[j].Count {
			return res[i].Count > res[j].Count
		}
		return res[i].Tag < res[j].Tag
	})
	return res
}

// DailyActivityFromTimestamps maps YYYY-MM-DD local dates to memo counts.
func DailyActivityFromTimestamps(times []time.Time) map[string]int {
	out := make(map[string]int)
	for _, ts := range times {
		if ts.IsZero() {
			continue
		}
		out[ts.Local().Format("2006-01-02")]++
	}
	return out
}

// DailyActivity maps YYYY-MM-DD local dates to memo counts from a memo slice.
func DailyActivity(items []Memo) map[string]int {
	out := make(map[string]int)
	for _, m := range items {
		ts := m.Timestamp()
		if ts.IsZero() {
			continue
		}
		out[ts.Local().Format("2006-01-02")]++
	}
	return out
}

var taskCheckboxPattern = regexp.MustCompile(`^(\s*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\])`)

// ToggleTaskLine toggles a Markdown task checkbox on 1-based line number `line`.
func ToggleTaskLine(content string, line int, checked bool) string {
	lines := strings.Split(content, "\n")
	if line < 1 || line > len(lines) {
		return content
	}
	mark := " "
	if checked {
		mark = "x"
	}
	idx := line - 1
	lines[idx] = taskCheckboxPattern.ReplaceAllString(lines[idx], "${1}"+mark+"${3}")
	return strings.Join(lines, "\n")
}

var zhWeekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// FormatMemoDate formats a memo timestamp in Memos's clean editorial Chinese style.
func FormatMemoDate(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	loc := t.Local()
	n := now.Local()
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
	day := time.Date(loc.Year(), loc.Month(), loc.Day(), 0, 0, 0, 0, n.Location())
	switch {
	case day.Equal(today):
		return "今天 " + loc.Format("15:04")
	case day.Equal(today.AddDate(0, 0, -1)):
		return "昨天 " + loc.Format("15:04")
	default:
		return fmt.Sprintf("%d年%d月%d日%s", loc.Year(), int(loc.Month()), loc.Day(), zhWeekdays[loc.Weekday()])
	}
}

// RelativeTime formats a timestamp concisely in Chinese for timeline cards.
func RelativeTime(t time.Time, now time.Time) string {
	return FormatMemoDate(t, now)
}
