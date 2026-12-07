package desktop

// textRevision contains the minimal suffix edit for two cumulative snapshots.
// It counts Unicode code points, not bytes or UTF-16 code units. The initial
// experiment uses ordinary Italian text (no combining-character sequences).
type textRevision struct {
	erase int
	append string
}

// planRevision never rewrites the common prefix. It works for appends,
// corrections, shorter hypotheses and repeated identical snapshots.
func planRevision(previous, next string) textRevision {
	a, b := []rune(previous), []rune(next)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return textRevision{erase: len(a)-i, append: string(b[i:])}
}

type simulatedResult struct {
	kind string
	text string
}

// Every result is cumulative, just as the eventual dictation display should
// be. This includes a deliberate rollback, split word, command replacement,
// punctuation, capitalization, an accented letter and an identical snapshot.
var revisionScenario = []simulatedResult{
	{"partial", "Oggi par"},
	{"partial", "Oggi parliamo"},
	{"partial", "Oggi parliamo di informatica"},
	{"partial", "Oggi parleremo"},
	{"partial", "Oggi parleremo di informatica"},
	{"partial", "Oggi parleremo di informatica punto fermo"},
	{"final", "Oggi parleremo di informatica."},
	{"partial", "Oggi parleremo di informatica. è"},
	{"partial", "Oggi parleremo di informatica. È già"},
	{"partial", "Oggi parleremo di informatica. È già tardi"},
	{"final", "Oggi parleremo di informatica. È già tardi."},
	{"final", "Oggi parleremo di informatica. È già tardi."},
}
