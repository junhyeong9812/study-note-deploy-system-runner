package execution

import (
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf8"
)

// MaxOutputBytes 는 응답에 싣는 출력의 끝부분 상한(명세 §14 · §15 "출력의 상한").
const MaxOutputBytes = 64 << 10

// outputTail 은 출력의 끝부분만 남긴다 — 출력이 끝없이 와도 메모리는 상한의 두 배를 넘지 않는다.
type outputTail struct {
	kept       []byte
	totalBytes int64
}

func (tail *outputTail) Write(chunk []byte) (int, error) {
	tail.totalBytes += int64(len(chunk))
	if len(chunk) >= MaxOutputBytes {
		tail.kept = append(tail.kept[:0], chunk[len(chunk)-MaxOutputBytes:]...)
		return len(chunk), nil
	}
	tail.kept = append(tail.kept, chunk...)
	if len(tail.kept) > 2*MaxOutputBytes {
		tail.kept = append(tail.kept[:0], tail.kept[len(tail.kept)-MaxOutputBytes:]...)
	}
	return len(chunk), nil
}

// result 는 끝부분(MaxOutputBytes 이하 · UTF-8)과 잘렸는지.
func (tail *outputTail) result() (string, bool) {
	kept := tail.kept
	if len(kept) > MaxOutputBytes {
		kept = kept[len(kept)-MaxOutputBytes:]
	}
	text := []rune(string(kept)) // 깨진 바이트는 U+FFFD 가 된다
	encoded := string(text)
	for len(encoded) > MaxOutputBytes { // U+FFFD(3바이트)로 늘었으면 앞에서 글자 단위로 버린다
		_, size := utf8.DecodeRuneInString(encoded)
		encoded = encoded[size:]
	}
	return encoded, tail.totalBytes > MaxOutputBytes
}

// copyMultiplexed 는 Docker 의 다중화 스트림(8바이트 머리 + 내용)에서 stdout 과 stderr 를 섞어 destination 에 쓴다.
// 틀과 틀 사이에서 스트림이 끝나면(io.EOF) nil. 틀의 머리나 몸 중간에서 끝나면 io.ErrUnexpectedEOF(명세 §16 — 조용히 정상으로 넘기지 않는다).
func copyMultiplexed(destination io.Writer, stream io.Reader) error {
	header := make([]byte, 8)
	buffer := make([]byte, 32<<10)
	for {
		if _, err := io.ReadFull(stream, header); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		remaining := int64(binary.BigEndian.Uint32(header[4:8]))
		copied, err := io.CopyBuffer(destination, io.LimitReader(stream, remaining), buffer)
		if err != nil {
			return err
		}
		if copied < remaining {
			return io.ErrUnexpectedEOF
		}
	}
}
