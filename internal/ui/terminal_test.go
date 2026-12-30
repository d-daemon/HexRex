package ui

import (
	"bytes"
	"io"
	"os"
	"sync"
	"testing"
)

func TestWritesNeverMix(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	term := NewTerminal(w)
	const size, rounds = 200_000, 20 // larger than a pipe holds, so the system splits each write
	got := make(chan []byte)
	go func() { b, _ := io.ReadAll(r); got <- b }()
	var wg sync.WaitGroup
	for i, write := range []func([]byte){
		func(b []byte) { term.Write(b) },
		func(b []byte) { io.Copy(term, bytes.NewReader(b)) },
		func(b []byte) { io.WriteString(term, string(b)) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range rounds {
				write(bytes.Repeat([]byte{byte('a' + i)}, size))
			}
		}()
	}
	wg.Wait()
	w.Close()
	b := <-got
	if len(b) != 3*rounds*size {
		t.Fatalf("%d bytes", len(b))
	}
	for i := 0; i < len(b); i += size {
		if bytes.Count(b[i:i+size], b[i:i+1]) != size {
			t.Fatal("two writes mixed")
		}
	}
}
