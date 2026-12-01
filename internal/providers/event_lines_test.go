package providers

import (
	"bufio"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func TestStreamWithByteByByteLineEndings(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n", "\r"} {
		t.Run(strings.NewReplacer("\r", "CR", "\n", "LF").Replace(ending), func(t *testing.T) {
			wire := "\ufeffdata: {\"id\":\"s1\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}" + ending + ending + "data: [DONE]" + ending + ending
			scanner := bufio.NewScanner(iotest.OneByteReader(strings.NewReader(wire)))
			scanner.Split(scanEventLine)
			stream := &httpStream{scanner: scanner, model: "m"}
			chunk, err := stream.Recv()
			require.NoError(t, err)
			require.Equal(t, "hi", chunk.Delta)
			_, err = stream.Recv()
			require.ErrorIs(t, err, io.EOF)
		})
	}
}
