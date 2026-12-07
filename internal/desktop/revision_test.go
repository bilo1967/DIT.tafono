package desktop

import "testing"

func TestRevisionScenario(t *testing.T) {
	var actual []rune
	for i, result := range revisionScenario {
		edit := planRevision(string(actual), result.text)
		if edit.erase > len(actual) { t.Fatalf("step %d erased outside its own text", i) }
		actual = append(actual[:len(actual)-edit.erase], []rune(edit.append)...)
		if string(actual) != result.text { t.Fatalf("step %d: %q, want %q", i, actual, result.text) }
	}
	if edit := planRevision(string(actual), string(actual)); edit.erase != 0 || edit.append != "" {
		t.Fatalf("replayed final would edit: %+v", edit)
	}
}

func TestRevisionMinimalSuffix(t *testing.T) {
	cases := []struct{ old, next string; erase int; append string }{
		{"", "Oggi", 0, "Oggi"},
		{"Oggi par", "Oggi parliamo", 0, "liamo"},
		{"Oggi parliamo", "Oggi parleremo", 4, "eremo"},
		{"È già qui", "È già", 4, ""},
		{"a capo", "\n", 6, "\n"},
		{"è", "È", 1, "È"},
		{"", "", 0, ""},
	}
	for _, c := range cases {
		if got := planRevision(c.old,c.next); got != (textRevision{erase:c.erase,append:c.append}) {
			t.Fatalf("%q -> %q: %+v",c.old,c.next,got)
		}
	}
}
