package index

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tangine/tangstd/go/pkg/atomicfile"
)

// An agent that opens docs reads README.md before it thinks of mdman status,
// so what status says about documents that are not there is kept in that file.
const reportName = "README.md"

// reportTag starts the first line of every report, whatever version wrote
// it. A README.md that starts otherwise was put there by someone else and is
// never touched.
const reportTag = "<!-- mdman:report"

// reportMark is the first line of a report.
const reportMark = reportTag + " · MDMan이 자동으로 쓰는 파일입니다. 직접 고친 내용은 다음 동기화 때 사라질 수 있습니다. -->"

// notesHead is the heading above the notes of a report.
const notesHead = "## 동기화하지 못한 것"

// reportTime starts the only line that differs between two reports of the
// same issues.
const reportTime = "- 기록 시각: "

// issueFilter selects the documents that mdman status lists with a reason.
const issueFilter = "state IN ('failed','partial','skipped') OR (state IN ('active','empty') AND reason!='')"

var errForeignReport = errors.New("docs/README.md was not written by mdman and is left as it is, so the issue report is not written. Move that file out of docs to get the report")

// reportNow is replaced by tests.
var reportNow = time.Now

type issue struct{ state, path, reason string }

// issueStates gives the order and the wording of the states in a report.
var issueStates = []struct{ state, label string }{
	{"failed", "변환 실패"},
	{"partial", "일부만 변환"},
	{"skipped", "건너뜀"},
	{"empty", "본문 없음"},
	{"active", "경고"},
}

// runNotes collects what one sync could not check and what no row of the index
// tells, such as a source folder that was not reachable. A nil *runNotes
// collects nothing.
type runNotes struct{ lines []string }

func (n *runNotes) add(err error) {
	if n == nil || err == nil {
		return
	}
	n.lines = append(n.lines, noteLines(err)...)
}

func (n *runNotes) all() []string {
	if n == nil {
		return nil
	}
	return n.lines
}

// noteLines turns a joined error into one line per cause.
func noteLines(err error) []string { return causes(err.Error()) }

// temporaryName is the random name atomicfile gives a file it is writing.
// With it, the same failure would read differently every time.
var temporaryName = regexp.MustCompile(`\.tmp-[0-9]+`)

// causes returns the lines of s that say something, each without line breaks
// and runs of blanks.
func causes(s string) []string {
	var lines []string
	for _, line := range strings.Split(temporaryName.ReplaceAllString(s, ".tmp-*"), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// oneLine keeps the causes of a reason apart on a single line.
func oneLine(s string) string { return strings.Join(causes(s), " / ") }

// code quotes s as Markdown code, also when s holds backquotes.
func code(s string) string {
	s = strings.NewReplacer("\n", " ", "\r", " ").Replace(s)
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	if len(fence) > 1 {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func readIssues(q sourceReader) ([]issue, error) {
	rows, err := q.Query("SELECT state,path,coalesce(reason,'') FROM files WHERE " + issueFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []issue
	for rows.Next() {
		var i issue
		if err = rows.Scan(&i.state, &i.path, &i.reason); err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rank := map[string]int{}
	for n, s := range issueStates {
		rank[s.state] = n
	}
	sort.SliceStable(list, func(a, b int) bool {
		if rank[list[a].state] != rank[list[b].state] {
			return rank[list[a].state] < rank[list[b].state]
		}
		return list[a].path < list[b].path
	})
	return list, nil
}

// renderReport puts what a reader must know into the first lines: who keeps
// this folder, when this was written, how many issues there are and what to do
// with the list.
func renderReport(issues []issue, notes []string, at time.Time) string {
	var b strings.Builder
	total := len(issues) + len(notes)
	b.WriteString(reportMark + "\n")
	if total == 0 {
		b.WriteString("# MDMan 보고: 이슈 없음\n\n")
	} else {
		fmt.Fprintf(&b, "# MDMan 보고: 이슈 %d건\n\n", total)
	}
	b.WriteString("- 이 폴더(`docs`)는 MDMan이 관리합니다. 원본 문서를 검색용 Markdown 사본(`000001.md` 등)으로 바꿔 모아 둔 곳입니다.\n")
	b.WriteString(reportTime + at.Format(time.RFC3339) + "\n")
	if total == 0 {
		b.WriteString("- 이슈: 0건. 변환에 실패했거나 건너뛴 문서가 없습니다.\n")
		b.WriteString("- 지원하지 않는 형식의 파일과 `.kmdignore`로 제외한 파일은 원래 이 폴더에 없습니다.\n")
	} else {
		var parts []string
		for _, s := range issueStates {
			n := 0
			for _, i := range issues {
				if i.state == s.state {
					n++
				}
			}
			if n > 0 {
				parts = append(parts, fmt.Sprintf("%s %d", s.label, n))
			}
		}
		if len(notes) > 0 {
			parts = append(parts, fmt.Sprintf("동기화하지 못한 것 %d", len(notes)))
		}
		fmt.Fprintf(&b, "- 이슈: %d건 (%s)\n", total, strings.Join(parts, ", "))
		b.WriteString("- **찾는 문서가 이 폴더에 없으면 \"없다\"고 답하기 전에 아래 목록부터 보세요.** 목록의 문서는 원본이 있지만 사본이 없거나 일부만 들어 있습니다.\n")
	}
	b.WriteString("- 이 파일은 `mdman sync`와 `mdman watch`가 이슈 내용이 바뀔 때만 다시 씁니다. 기록 시각 뒤의 상태는 작업 폴더(이 폴더의 상위 폴더)에서 `mdman status`로 확인하세요.\n")
	if len(notes) > 0 {
		b.WriteString("\n" + notesHead + "\n\n마지막 동기화가 아래 일을 끝내지 못했습니다. 관련된 원본의 사본은 이전 상태 그대로이며 새 문서와 바뀐 내용이 빠져 있을 수 있습니다.\n\n")
		for _, note := range notes {
			b.WriteString("- " + note + "\n")
		}
	}
	if len(issues) > 0 {
		b.WriteString("\n## 이슈 목록\n\n상태 · 원본 경로 · 사유 순서입니다. 상대 경로는 작업 폴더 기준입니다.\n\n")
		label := map[string]string{}
		for _, s := range issueStates {
			label[s.state] = s.label
		}
		for _, i := range issues {
			fmt.Fprintf(&b, "- %s(%s) · %s · %s\n", label[i.state], i.state, code(i.path), oneLine(i.reason))
		}
	}
	return b.String()
}

// ownReport reads the report in docs. It returns errForeignReport for anything
// at that name that is not a report, and os.ErrNotExist when nothing is there.
func ownReport(file string) (string, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errForeignReport
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	text := string(raw)
	first, _, _ := strings.Cut(strings.TrimPrefix(text, "\ufeff"), "\n")
	if !strings.HasPrefix(first, reportTag) {
		return "", errForeignReport
	}
	return text, nil
}

// listed returns the entries of a report: its notes and its issues.
func listed(text string) []string {
	var entries []string
	_, lists, _ := strings.Cut(text, "\n## ")
	for _, line := range strings.Split(lists, "\n") {
		if strings.HasPrefix(line, "- ") {
			entries = append(entries, strings.TrimSuffix(line, "\r"))
		}
	}
	return entries
}

// keptNotes returns the notes of a report, for a run that does not look at
// the sources again and so cannot tell whether they still hold.
func keptNotes(text string) []string {
	_, rest, found := strings.Cut(text, "\n"+notesHead+"\n")
	if !found {
		return nil
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	var notes []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- ") {
			notes = append(notes, strings.TrimSuffix(strings.TrimPrefix(line, "- "), "\r"))
		}
	}
	return notes
}

// onlyAdds reports whether every entry of the report old is in the report
// text as well.
func onlyAdds(old, text string) bool {
	now := map[string]bool{}
	for _, entry := range listed(text) {
		now[entry] = true
	}
	for _, entry := range listed(old) {
		if !now[entry] {
			return false
		}
	}
	return true
}

// reportScope says how much a run knows when it updates the report.
type reportScope int

const (
	// finished: the run looked at every source, so the report is replaced.
	finished reportScope = iota
	// underway: documents are still waiting, so the report only gains
	// entries. What it listed before may be solved by the end, or not.
	underway
	// selected: the run looked at the documents with issues only, so the
	// notes about sources stay as they are.
	selected
)

// withoutTime drops the line that holds the time of writing.
func withoutTime(text string) string {
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(line, reportTime) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// updateReport brings docs/README.md in line with the index. The file appears
// with the first issue and from then on says so when none is left. It is
// written only when the issues differ from those in the file. The caller holds
// the write lock of the index, as for every file in docs.
func updateReport(q sourceReader, notes []string, scope reportScope) error {
	issues, err := readIssues(q)
	if err != nil {
		return err
	}
	file := filepath.Join("docs", reportName)
	old, err := ownReport(file)
	missing := errors.Is(err, os.ErrNotExist)
	if len(issues)+len(notes) == 0 && (missing || errors.Is(err, errForeignReport)) {
		return nil
	}
	if err != nil && !missing {
		return err
	}
	if scope == selected {
		kept := keptNotes(old)
		for _, note := range notes {
			if !slices.Contains(kept, note) {
				kept = append(kept, note)
			}
		}
		notes = kept
	}
	text := renderReport(issues, notes, reportNow())
	if !missing && withoutTime(old) == withoutTime(text) {
		return nil
	}
	if scope == underway && (len(issues)+len(notes) == 0 || !onlyAdds(old, text)) {
		return nil
	}
	return atomicfile.WriteFile(file, []byte(text), 0o600)
}

// reportIssues is updateReport for a sync that goes on whatever happens to the
// report. Only the end of a sync says why the report could not be written.
func reportIssues(db *sql.DB, notes []string, scope reportScope) {
	if err := updateReport(db, notes, scope); err != nil && scope != underway {
		fmt.Fprintln(os.Stderr, "WARN: issue report not written:", err)
	}
}
