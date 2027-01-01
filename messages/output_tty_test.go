//go:build linux || darwin

package messages_test

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/UpCloudLtd/progress/messages"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

func openTTY(t *testing.T, rows, cols uint16) (*os.File, func() string) {
	t.Helper()

	master, tty, err := pty.Open()
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, tty.Close())
		assert.NoError(t, master.Close())
	})

	require.NoError(t, pty.Setsize(tty, &pty.Winsize{Rows: rows, Cols: cols}))
	// Keep the terminal from translating LF to CRLF.
	_, err = term.MakeRaw(int(tty.Fd())) // #nosec G115 -- File-descriptor should be safe to convert into int.
	require.NoError(t, err)

	reader := bufio.NewReader(master)
	return tty, func() string {
		t.Helper()
		// Delimit each render, including one that wrote nothing, without relying on timeouts.
		_, err := tty.WriteString("\x00")
		require.NoError(t, err)
		frame, err := reader.ReadString(0)
		require.NoError(t, err)
		return strings.TrimSuffix(frame, "\x00")
	}
}

func TestMessageRenderer_TTY(t *testing.T) {
	t.Parallel()
	tty, readFrame := openTTY(t, 2, 12)
	cfg := messages.GetDefaultOutputConfig()
	cfg.Target = tty
	cfg.DisableColors = true
	cfg.InProgressAnimation = []string{"a", "b"}
	renderer := messages.NewMessageRenderer(cfg)
	store := messages.NewMessageStore()

	msg := messages.Message{Message: "Copy", Status: messages.MessageStatusStarted, ProgressMessage: "25%"}
	require.NoError(t, store.Add(msg))
	renderer.RenderMessageStore(store)
	assert.Equal(t, "a Copy 25%  \n", readFrame())

	msg.ProgressMessage = "50%"
	require.NoError(t, store.Add(msg))
	renderer.RenderMessageStore(store)
	assert.Equal(t, "\r\x1b[A\x1b[Kb Copy 50%  \n", readFrame())

	renderer.RenderMessageStore(store)
	assert.Equal(t, "\r\x1b[A\x1b[Ka Copy 50%  \n", readFrame())

	msg.Status = messages.MessageStatusSuccess
	msg.ProgressMessage = ""
	require.NoError(t, store.Add(msg))
	renderer.RenderMessageStore(store)
	assert.Equal(t, "\r\x1b[A\x1b[K✓ Copy      \n", readFrame())

	renderer.RenderMessageStore(store)
	assert.Empty(t, readFrame())
}

func TestMessageRenderer_TTYResize(t *testing.T) {
	t.Parallel()
	tty, readFrame := openTTY(t, 3, 11)
	cfg := messages.GetDefaultOutputConfig()
	cfg.Target = tty
	cfg.DisableColors = true
	cfg.InProgressAnimation = []string{"*"}
	renderer := messages.NewMessageRenderer(cfg)
	store := messages.NewMessageStore()
	for i, name := range []string{"one", "two", "three"} {
		require.NoError(t, store.Add(messages.Message{
			Message: name,
			Status:  messages.MessageStatusStarted,
			Created: time.Unix(int64(i), 0),
		}))
	}

	// Leave one row for the final newline.
	renderer.RenderMessageStore(store)
	assert.Equal(t, "* one      \n* two      \n", readFrame())

	// Each old row now wraps across two lines. Clear all four before redrawing.
	require.NoError(t, pty.Setsize(tty, &pty.Winsize{Rows: 4, Cols: 6}))
	renderer.RenderMessageStore(store)
	assert.Equal(t, "\r"+strings.Repeat("\x1b[A\x1b[K", 4)+"* one \n* two \n* thr…\n", readFrame())
}

func TestMessageRenderer_TTYWithoutAnimations(t *testing.T) {
	t.Parallel()
	tty, readFrame := openTTY(t, 2, 8)
	cfg := messages.GetDefaultOutputConfig()
	cfg.Target = tty
	cfg.DisableColors = true
	cfg.DisableAnimations = true
	renderer := messages.NewMessageRenderer(cfg)
	store := messages.NewMessageStore()
	require.NoError(t, store.Add(messages.Message{
		Message: "Copy", Status: messages.MessageStatusStarted, ProgressMessage: "25%",
	}))

	renderer.RenderMessageStore(store)
	assert.Equal(t, "> Copy  \n", readFrame())
	renderer.RenderMessageStore(store)
	assert.Empty(t, readFrame())
}
