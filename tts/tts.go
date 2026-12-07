package tts

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/dannywolfmx/go-tts/player"
	"github.com/hajimehoshi/go-mp3"
	"github.com/hajimehoshi/oto/v2"
)

// maxTextLength is the maximum text length the Google translate tts endpoint
// accepts in a single request (counted in UTF-16 code units). Longer texts get
// a 400 response.
const maxTextLength = 200

var queue = make(chan *player.Native)
var actualPlaying *player.Native

type TTS struct {
	//The actual player in play mode
	autoplay      bool
	lang          string
	queue         []*player.Native
	onPlayerEnds  func(text string)
	onPlayerStart func(text string)
	otoCtx        *oto.Context
	isNextActive  bool
	mu            sync.Mutex
}

func NewTTS(lang string, sampleRate int) *TTS {
	// Number of channels (aka locations) to play sounds from. Either 1 or 2.
	// 1 is mono sound, and 2 is stereo (most speakers are stereo).
	numOfChannels := 2

	// Bytes used by a channel to represent one sample. Either 1 or 2 (usually 2).
	audioBitDepth := 2

	// Remember that you should **not** create more than one context
	otoCtx, readyChan, err := oto.NewContext(sampleRate, numOfChannels, audioBitDepth)

	if err != nil {
		log.Fatalf("Error on read oto: %s", err)
		return nil
	}
	// It might take a bit for the hardware audio devices to be ready, so we wait on the channel.
	<-readyChan

	return &TTS{
		lang:   lang,
		otoCtx: otoCtx,
	}
}

func (t *TTS) Add(text string) error {

	otoPlayer, err := getVoiceText(text, t.lang, t.otoCtx)
	if err != nil {
		return err
	}

	queue <- player.NewNativePlayer(text, otoPlayer)

	return nil
}

func (t *TTS) Continue() {
	t.otoCtx.Resume()
}

func getVoiceText(text, lang string, ctx *oto.Context) (oto.Player, error) {
	reader, err := getVoiceReader(text, lang)
	if err != nil {
		return nil, err
	}

	return ctx.NewPlayer(reader), nil
}

// getVoiceReader returns the decoded audio of text. Texts longer than
// maxTextLength are requested in chunks and the decoded chunks are played
// one after the other.
func getVoiceReader(text, lang string) (io.Reader, error) {
	chunks := splitText(text, maxTextLength)
	readers := make([]io.Reader, 0, len(chunks))

	for _, chunk := range chunks {
		buff, err := getSpeech(chunk, lang)
		if err != nil {
			return nil, fmt.Errorf("error reading voice: %s", err)
		}

		// Decode file
		decoder, err := mp3.NewDecoder(bytes.NewReader(buff))
		if err != nil {
			return nil, fmt.Errorf("mp3.NewDecoder failed: %s", err)
		}

		readers = append(readers, decoder)
	}

	return io.MultiReader(readers...), nil
}

// splitText splits text in chunks of at most size characters, cutting between
// words. A word longer than size is cut in pieces of size characters.
func splitText(text string, size int) []string {
	if textLength(text) <= size {
		return []string{text}
	}

	var chunks []string
	chunk, chunkLen := "", 0

	for _, word := range strings.Fields(text) {
		wordLen := textLength(word)

		if chunkLen > 0 && chunkLen+1+wordLen <= size {
			chunk += " " + word
			chunkLen += 1 + wordLen
			continue
		}

		if chunkLen > 0 {
			chunks = append(chunks, chunk)
		}

		for wordLen > size {
			cut, cutLen := 0, 0
			for i, r := range word {
				if cutLen+runeLength(r) > size {
					cut = i
					break
				}
				cutLen += runeLength(r)
			}

			chunks = append(chunks, word[:cut])
			word, wordLen = word[cut:], wordLen-cutLen
		}

		chunk, chunkLen = word, wordLen
	}

	if chunkLen > 0 {
		chunks = append(chunks, chunk)
	}

	return chunks
}

// textLength returns the length of text as the tts server counts it: in UTF-16
// code units, so characters like emojis count as 2.
func textLength(text string) int {
	n := 0
	for _, r := range text {
		n += runeLength(r)
	}
	return n
}

func runeLength(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

func (t *TTS) Next() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if actualPlaying != nil {
		actualPlaying.Stop()
	}
}

func (t *TTS) OnPlayerEnds(action func(string)) {
	t.onPlayerEnds = action
}

func (t *TTS) OnPlayerStart(action func(string)) {
	t.onPlayerStart = action
}

func (t *TTS) Pause() {
	t.otoCtx.Suspend()
}

func (t *TTS) Play() {
	go play(t)
}

func play(t *TTS) {
	for player := range queue {
		t.mu.Lock()
		actualPlaying = player
		t.mu.Unlock()
		//EmitEvent
		if t.onPlayerStart != nil {
			t.onPlayerStart(player.GetText())
		}

		//Play the song
		if err := player.Play(); err != nil {
			log.Printf("Error reading voice: %s", err)
		}

		if t.onPlayerEnds != nil {
			t.onPlayerEnds(player.GetText())
		}
	}
}

func (t *TTS) Stop() {

}

func getSpeech(text, lang string) ([]byte, error) {

	url := fmt.Sprintf("https://translate.google.com/translate_tts?ie=UTF-8&tl=%s&client=tw-ob&q=%s", lang, url.QueryEscape(text))
	resp, err := http.Get(url)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tts server returned %s", resp.Status)
	}

	return io.ReadAll(resp.Body)
}
