package tts

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

const lang = "es"

const sampleRate = 27000

// TestPause is a blocking thread test
func TestPause(t *testing.T) {
	voice := NewTTS(lang, sampleRate)
	voice.Play()
	var wg sync.WaitGroup

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Pause()
		time.Sleep(2 * time.Second)
		voice.Continue()
		time.Sleep(4 * time.Second)
		wg.Done()
	}(t)

	voice.Add("Soy una frase de prueba, para demostrar el nivel de pitch en el audio y su velocidad")

	wg.Wait()
}

// TestPlay is a blocking thread test
func TestNext(t *testing.T) {
	voice := NewTTS(lang, sampleRate)
	var wg sync.WaitGroup
	voice.Play()

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(1 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(3 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(4 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	voice.Add("test prueba 1, test prueba 1, test prueba 1")
	voice.Add("test prueba 2, test prueba 2, test prueba 2")
	voice.Add("test prueba 3, test prueba 3, test prueba 3")
	voice.Add("test prueba 4, test prueba 4, test prueba 4")
	voice.Add("test prueba 5, test prueba 5, test prueba 5")
	fmt.Println("Terminado")

	wg.Wait()
}

// TestPlay is a blocking thread test
func TestNextRaceCondition(t *testing.T) {
	voice := NewTTS(lang, sampleRate)
	var wg sync.WaitGroup
	voice.Play()

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	wg.Add(1)
	go func(t *testing.T) {
		time.Sleep(2 * time.Second)
		voice.Next()
		wg.Done()
	}(t)

	voice.Add("test prueba 1, test prueba 1, test prueba 1")
	voice.Add("test prueba 2, test prueba 2, test prueba 2")
	voice.Add("test prueba 3, test prueba 3, test prueba 3")
	voice.Add("test prueba 4, test prueba 4, test prueba 4")
	voice.Add("test prueba 5, test prueba 5, test prueba 5")

	wg.Wait()
}

// TestPlay is a blocking thread test
func TestPlay(t *testing.T) {
	voice := NewTTS(lang, sampleRate)
	voice.Play()

	voice.Add("test prueba")
	voice.Add("test prueba")
	voice.Add("test prueba")
}

func TestPlayActiveAutoplay(t *testing.T) {
	voice := NewTTS(lang, sampleRate)
	voice.Play()

	if !voice.autoplay {
		t.Fatal("Autoplay is not set to true")
	}

}

func TestSplitText(t *testing.T) {
	cases := []struct {
		name string
		text string
		size int
		want []string
	}{
		{"short text is untouched", "hola  mundo ", 20, []string{"hola  mundo "}},
		{"split between words", "uno dos tres cuatro", 8, []string{"uno dos", "tres", "cuatro"}},
		{"long word is cut", "abcdefghij xy", 4, []string{"abcd", "efgh", "ij", "xy"}},
		{"counts characters not bytes", "ñañaña ñañaña", 6, []string{"ñañaña", "ñañaña"}},
		{"emojis count as 2", "ab😀 cd😀😀", 4, []string{"ab😀", "cd😀", "😀"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := splitText(c.text, c.size)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("splitText(%q, %d) = %q, want %q", c.text, c.size, got, c.want)
			}
		})
	}
}

func TestSplitTextMaxLength(t *testing.T) {
	text := strings.Repeat("prueba de un mensaje largo del chat 😀, ", 20) + strings.Repeat("a😀", 150)

	chunks := splitText(text, maxTextLength)
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}

	for _, chunk := range chunks {
		if n := len(utf16.Encode([]rune(chunk))); n > maxTextLength {
			t.Fatalf("chunk has length %d, max is %d: %q", n, maxTextLength, chunk)
		}
	}

	noSpaces := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if noSpaces(strings.Join(chunks, "")) != noSpaces(text) {
		t.Fatal("text was lost while splitting")
	}
}

// TestGetVoiceReaderLongText requests the audio of a text longer than the
// 200 characters accepted by the tts server in a single request.
func TestGetVoiceReaderLongText(t *testing.T) {
	if testing.Short() {
		t.Skip("needs network access")
	}

	text := strings.Repeat("test prueba 😀, ", 30)

	reader, err := getVoiceReader(text, lang)
	if err != nil {
		t.Fatal(err)
	}

	n, err := io.Copy(io.Discard, reader)
	if err != nil {
		t.Fatal(err)
	}

	if n == 0 {
		t.Fatal("no audio was decoded")
	}
}
