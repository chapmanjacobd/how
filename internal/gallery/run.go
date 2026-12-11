package gallery

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// Run drives the gallery on an interactive terminal until the user quits or
// selects an entry. It restores the terminal before returning.
func Run(ctx context.Context, m *Model, in io.Reader, out io.Writer) (Selection, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		oldState, err := term.MakeRaw(int(f.Fd()))
		if err != nil {
			return Selection{}, err
		}
		defer func() { _ = term.Restore(int(f.Fd()), oldState) }()
	}

	if _, err := io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?7l"); err != nil {
		return Selection{}, err
	}
	defer func() {
		_, _ = io.WriteString(out, "\x1b[?7h\x1b[?25h\x1b[?1049l")
	}()

	if f, ok := out.(*os.File); ok {
		if width, height, err := term.GetSize(int(f.Fd())); err == nil {
			m.Resize(width, height)
		}
	}
	if err := draw(out, m.View()); err != nil {
		return Selection{}, err
	}

	type readResult struct {
		data []byte
		err  error
	}
	reads := make(chan readResult)
	done := make(chan struct{})
	defer close(done)
	go func() {
		buffer := make([]byte, 256)
		for {
			n, err := in.Read(buffer)
			data := append([]byte(nil), buffer[:n]...)
			select {
			case reads <- readResult{data: data, err: err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	var pending []byte
	for {
		select {
		case <-ctx.Done():
			return Selection{}, ctx.Err()
		case <-ticker.C:
			f, ok := out.(*os.File)
			if !ok {
				continue
			}
			width, height, err := term.GetSize(int(f.Fd()))
			if err != nil || (width == m.width && height == m.height) {
				continue
			}
			m.Resize(width, height)
			if err := draw(out, m.View()); err != nil {
				return Selection{}, err
			}
		case result := <-reads:
			if len(result.data) > 0 {
				pending = append(pending, result.data...)
				var events []Event
				events, pending = ParseEvents(pending)
				for _, event := range events {
					switch m.Handle(event) {
					case ActionQuit:
						return Selection{}, nil
					case ActionSelect:
						return m.Selection(), nil
					case ActionCopy:
						entry, ok := m.Selected()
						if !ok {
							continue
						}
						if _, err := io.WriteString(out, OSC52(entry.Command)); err != nil {
							return Selection{}, err
						}
						m.SetStatus("copied command to the clipboard (OSC 52)")
					}
				}
				if err := draw(out, m.View()); err != nil {
					return Selection{}, err
				}
			}
			if result.err != nil {
				if result.err == io.EOF {
					return Selection{}, nil
				}
				return Selection{}, result.err
			}
		}
	}
}

func draw(out io.Writer, view string) error {
	lines := strings.Split(view, "\n")
	var b strings.Builder
	b.Grow(len(view) + len(lines)*10 + 24)
	b.WriteString("\x1b[?2026h\x1b[H")
	for i, line := range lines {
		b.WriteString(line)
		b.WriteString("\x1b[K")
		if i < len(lines)-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\x1b[?2026l")
	_, err := fmt.Fprint(out, b.String())
	return err
}
