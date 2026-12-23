package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// setPassword gives the house a new password when nobody knows the present one. It is read
// from standard input and never from an argument: those are seen by everybody who may list
// the processes of the machine, and stay in the shell's history. The server may be running.
func setPassword(ctx context.Context, st *store.Store, in io.Reader, stderr io.Writer) error {
	restore := func() {}
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		fmt.Fprint(stderr, "New house password: ")
		restore = hideTyping(f)
	}
	line, err := bufio.NewReader(io.LimitReader(in, 4096)).ReadString('\n')
	restore()
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("Can't read the password: %w", err)
	}
	if err := auth.New(st, auth.Options{}).SetPassword(ctx, strings.TrimRight(line, "\r\n")); err != nil {
		if no, ok := errors.AsType[*auth.Error](err); ok {
			return errors.New(no.Message)
		}
		return err
	}
	_, err = fmt.Fprintln(stderr, "The house has a new password. Screens that are signed in stay signed in; an adult can remove them in Settings, under Screens.")
	return err
}

func isTerminal(f *os.File) bool {
	i, err := f.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0
}
