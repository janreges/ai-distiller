package summary

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

var colourStats = Stats{OriginalBytes: 6400, DistilledBytes: 1400, FileCount: 1, IsStdout: true, Printed: true}

// A summary written anywhere but a terminal carries no ANSI colour code, for
// every summary type: a pipe or a buffer keeps the codes as text, and an MCP
// client shows them as "\u001b[31m".
func TestSummaryHasNoColourCodesOutsideATerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	for _, format := range []string{"visual-progress-bar", "stock-ticker", "speedometer-dashboard", "minimalist-sparkline", "ci-friendly", "json"} {
		var buf bytes.Buffer
		if err := Print(&buf, colourStats, Options{Format: format}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "\x1b") {
			t.Errorf("%s into a buffer: colour code in %q", format, buf.String())
		}

		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := Print(w, colourStats, Options{Format: format}); err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		piped, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(piped), "\x1b") {
			t.Errorf("%s into a pipe: colour code in %q", format, piped)
		}
	}
}

// Without colour the bar still shows the ratio: solid blocks for the saved
// part, dots for the rest.
func TestBarWithoutColourShowsTheRatioInBlocks(t *testing.T) {
	var buf bytes.Buffer
	if err := Print(&buf, colourStats, Options{Format: "visual-progress-bar"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "[███████████░░░░]") {
		t.Errorf("bar of 78%% in 15 cells expected, got %q", buf.String())
	}
}

// NO_COLOR turns the colour off also when the caller passes NoColor false.
func TestNoColorEnvironmentTurnsColourOff(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	bar, ok := GetFormatter(Options{Format: "visual-progress-bar"}).(*BarFormatter)
	if !ok || !bar.NoColor {
		t.Fatalf("visual-progress-bar with NO_COLOR set: NoColor = false (%#v)", bar)
	}
}

// For a terminal the bar keeps its green and red dots.
func TestColouredBarForATerminal(t *testing.T) {
	bar := (&BarFormatter{}).buildColoredProgressBar(50, 10, true)
	if bar != "\033[32m░░░░░\033[0m\033[31m░░░░░\033[0m" {
		t.Errorf("coloured bar = %q", bar)
	}
}
