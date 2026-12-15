package term

import (
	"reflect"
	"testing"
)

func TestDecode(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []Event
	}{
		{"letters", "jG", []Event{{Kind: Rune, Rune: 'j'}, {Kind: Rune, Rune: 'G'}}},
		{"unicode", "é日", []Event{{Kind: Rune, Rune: 'é'}, {Kind: Rune, Rune: '日'}}},
		{"control keys", "\x04\x15\x03", []Event{{Kind: Ctrl, Rune: 'd'}, {Kind: Ctrl, Rune: 'u'}, {Kind: Ctrl, Rune: 'c'}}},
		{"enter tab backspace", "\r\t\x7f", []Event{{Kind: Enter}, {Kind: Tab}, {Kind: Backspace}}},
		{"arrows", "\x1b[A\x1b[B\x1b[C\x1b[D", []Event{{Kind: Up}, {Kind: Down}, {Kind: Right}, {Kind: Left}}},
		{"application arrows", "\x1bOA\x1bOB", []Event{{Kind: Up}, {Kind: Down}}},
		{"modified arrow", "\x1b[1;5A", []Event{{Kind: Up}}},
		{"paging", "\x1b[5~\x1b[6~\x1b[H\x1b[F\x1b[1~\x1b[4~", []Event{{Kind: PageUp}, {Kind: PageDown}, {Kind: Home}, {Kind: End}, {Kind: Home}, {Kind: End}}},
		{"wheel", "\x1b[<64;10;5M\x1b[<65;10;5M", []Event{{Kind: WheelUp}, {Kind: WheelDown}}},
		{"wheel with modifier", "\x1b[<68;10;5M", []Event{{Kind: WheelUp}}},
		{"clicks are ignored", "\x1b[<0;10;5M\x1b[<0;10;5m", nil},
		{"reports", "\x1b[6;20;10t\x1b[?62;4c", []Event{{Kind: Report, Report: "6;20;10t"}, {Kind: Report, Report: "?62;4c"}}},
		{"strings are swallowed", "\x1bP>|tmux 3.4\x1b\\j\x1b]11;rgb:0/0/0\x07k", []Event{{Kind: Rune, Rune: 'j'}, {Kind: Rune, Rune: 'k'}}},
		{"unknown sequences are ignored", "\x1b[200~x\x1b[?1;2$yq", []Event{{Kind: Rune, Rune: 'x'}, {Kind: Rune, Rune: 'q'}}},
		{"alt keys are ignored", "\x1bxj", []Event{{Kind: Rune, Rune: 'j'}}},
	}
	for _, c := range cases {
		var d Decoder
		got := d.Feed([]byte(c.input))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
		if d.Pending() {
			t.Errorf("%s: input left pending", c.name)
		}
	}
}

func TestDecodeSplitInput(t *testing.T) {
	whole := "a\x1b[<65;10;5M\x1b[6;20;10té\x1b[B"
	var d Decoder
	want := d.Feed([]byte(whole))
	for split := 1; split < len(whole); split++ {
		var d Decoder
		got := append(d.Feed([]byte(whole[:split])), d.Feed([]byte(whole[split:]))...)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("split at %d: got %+v, want %+v", split, got, want)
		}
	}
}

func TestLoneEscapeNeedsFlush(t *testing.T) {
	var d Decoder
	if got := d.Feed([]byte{0x1b}); len(got) != 0 || !d.Pending() {
		t.Fatalf("lone escape decoded early: %+v", got)
	}
	if got := d.Flush(); !reflect.DeepEqual(got, []Event{{Kind: Escape}}) {
		t.Errorf("flush gave %+v", got)
	}
	if d.Pending() {
		t.Error("still pending after flush")
	}
	if got := d.Feed([]byte("\x1b[")); len(got) != 0 {
		t.Fatalf("partial sequence decoded: %+v", got)
	}
	if got := d.Flush(); len(got) != 0 {
		t.Errorf("flushing a partial sequence gave %+v", got)
	}
}

func TestEndlessSequenceIsDropped(t *testing.T) {
	var d Decoder
	junk := append([]byte("\x1bP"), make([]byte, maxSequence+10)...)
	for i := 2; i < len(junk); i++ {
		junk[i] = 'x'
	}
	d.Feed(junk)
	if got := d.Feed([]byte("j")); !reflect.DeepEqual(got, []Event{{Kind: Rune, Rune: 'j'}}) {
		t.Errorf("decoder did not recover: %+v", got)
	}
}
