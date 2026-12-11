package transcript

import (
	"strings"
	"testing"
)

func TestAThreadRunsContextReadsItsChatAndThreadFromTheirLayers(t *testing.T) {
	t.Parallel()
	in := RunInput{}
	in.Layers.Cause.Message.ID = "m3"
	in.Layers.Thread = []Message{
		{ID: "m1", Author: "Ana", Body: "the checkout p99 spiked", Reactions: "+1 2"},
		{ID: "m2", Author: "Bo", Body: "since the deploy", Digested: true},
		{ID: "m3", Author: "Ana", Body: "@observer what changed?"},
		{ID: "m4", Author: "Observer", Body: "a rollback"},
	}
	in.LeftOut.Thread = 3
	root := Message{ID: "m0", Author: "Cy", Body: "checkout looks slow"}
	in.Layers.Chat = Chat{
		Root:    &root,
		Digests: []Digest{{ThreadID: "t9", Text: "is cart slow?", State: "done", ResultKind: "answer", Title: "Cart"}, {ThreadID: "t8", Text: "who owns it?"}},
	}
	in.LeftOut.Chat = 2

	want := strings.Join([]string{
		"The thread is on this message in the chat:\n[m0] Cy: checkout looks slow",
		"Other threads in this chat:\n- is cart slow? [done, answer] - Cart (thread t9)\n- who owns it? (thread t8)\n- ... and 2 more entries left out",
		"The request was asked in this thread (earlier messages, oldest first):\n\n[m1] Ana: the checkout p99 spiked\n(reactions: +1 2)\n\n[m2] Bo (shortened): since the deploy\n\n... 3 earlier messages left out",
		"Posted in this thread after the request (oldest first):\n\n[m4] Observer: a rollback",
	}, "\n\n")
	if got := ThreadContext(in); got != want {
		t.Errorf("thread context =\n%s\nwant\n%s", got, want)
	}
}

func TestAnInlineRunsContextIsItsEarlierChatTurns(t *testing.T) {
	t.Parallel()
	in := RunInput{}
	in.Layers.Cause.Message.ID = "m2"
	in.Layers.Chat = Chat{Messages: []Message{{ID: "m0", Author: "Ada", Body: "Is checkout slow?"}, {ID: "m1", Author: "Observer", Body: "No."}}}
	want := "Earlier in this chat (oldest first):\n\n[m0] Ada: Is checkout slow?\n\n[m1] Observer: No."
	if got := ThreadContext(in); got != want {
		t.Errorf("thread context = %q, want %q", got, want)
	}
}

func TestARunWithNothingBeforeItHasNoThreadContext(t *testing.T) {
	t.Parallel()
	alone := RunInput{}
	alone.Layers.Cause.Message.ID = "m1"
	alone.Layers.Thread = []Message{{ID: "m1", Author: "Ada", Body: "hello"}}
	if got := ThreadContext(alone); got != "" {
		t.Errorf("thread context = %q", got)
	}
	stored := "kept"
	if got := ThreadContextOf(nil, &stored); got != &stored {
		t.Errorf("a run with no input lost its stored context: %v", got)
	}
	if got := ThreadContextOf(&alone, &stored); got != nil {
		t.Errorf("a run with an input kept the stored context %q", *got)
	}
	in := RunInput{}
	in.Layers.Chat = Chat{Messages: []Message{{ID: "m0", Author: "Ada", Body: "hi"}}}
	if got := ThreadContextOf(&in, nil); got == nil || !strings.Contains(*got, "[m0] Ada: hi") {
		t.Errorf("thread context = %v", got)
	}
}
