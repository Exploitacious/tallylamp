package media

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// An encoder whose panel was killed would run for ever: nobody closes its pipes.
func TestEncoderEndsWithItsPanel(t *testing.T) {
	if os.Getenv("PANEL_TO_KILL") != "" {
		p, err := (&Generator{FFmpeg: "/bin/sh"}).start(t.Context(), []string{"-c", "trap '' TERM PIPE; while :; do sleep 1; done"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("\nencoder %d\n", p.cmd.Process.Pid)
		select {}
	}
	panel := exec.Command(os.Args[0], "-test.run=^TestEncoderEndsWithItsPanel$")
	panel.Env = append(os.Environ(), "PANEL_TO_KILL=1")
	out, err := panel.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := panel.Start(); err != nil {
		t.Fatal(err)
	}
	var stat string
	for in := bufio.NewScanner(out); stat == "" && in.Scan(); {
		if pid, ok := strings.CutPrefix(in.Text(), "encoder "); ok {
			stat = "/proc/" + pid + "/stat"
		}
	}
	runs := func() bool {
		b, err := os.ReadFile(stat)
		return err == nil && !strings.Contains(string(b), ") Z ")
	}
	if !runs() {
		t.Fatal("the encoder is not running")
	}
	if err := panel.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = panel.Wait() // it was killed
	for end := time.Now().Add(5 * time.Second); runs(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the encoder is still running")
		}
	}
}
