package place

import (
	"strings"
	"testing"
)

// the file as agreed with codex: rows as strings, [x, y] from zero on a level by index, the editor's own key ignored;
// refused: an unknown cell character, a gate off its level. CONTROL: the good file reads, and its gate is where given.
func TestReadMap(t *testing.T) {
	good := `{"levels":[{"storey":"s1","rows":["#+#"]}],"gates":[{"id":"d","level":0,"at":[1,0],"open":true,"way":[1,0]}],
	 "marks":[{"id":"m","kind":"meeting_point","level":0,"at":[2,0]}],"editor":{"zoom":2}}`
	m, err := ReadMap([]byte(good))
	if err != nil || m.Gates[0].At != P(1, 0) || m.Gates[0].Way != [2]int{1, 0} || len(m.Cells("m")) != 1 {
		t.Fatalf("CONTROL: %v %+v", err, m)
	}
	for bad, why := range map[string]string{
		strings.Replace(good, `"#+#"`, `"#x#"`, 1):           "is no cell",
		strings.Replace(good, `"at":[1,0]`, `"at":[5,0]`, 1): "off level",
	} {
		if _, err := ReadMap([]byte(bad)); err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("%q: %v", why, err)
		}
	}
}
