package execution

import (
	"archive/tar"
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"runner/internal/submission"
)

func frame(stream byte, payload string) []byte {
	header := make([]byte, 8)
	header[0] = stream
	binary.BigEndian.PutUint32(header[4:], uint32(len(payload)))
	return append(header, payload...)
}

func TestOutputTail_끝부분만_남기고_잘림을_표시한다(t *testing.T) {
	var stream bytes.Buffer
	for index := 0; index < 300; index++ {
		stream.Write(frame(1, strings.Repeat("y", 1023)+"\n"))
	}
	stream.Write(frame(2, "가 END\n"))
	tail := &outputTail{}
	if err := copyMultiplexed(tail, &stream); err != nil {
		t.Fatal(err)
	}
	output, truncated := tail.result()
	if !truncated || len(output) > MaxOutputBytes || !strings.HasSuffix(output, "가 END\n") || !utf8.ValidString(output) {
		t.Fatalf("truncated=%v len=%d 끝=%q", truncated, len(output), output[len(output)-10:])
	}

	small := &outputTail{}
	_ = copyMultiplexed(small, bytes.NewReader(frame(1, "1 passed\n")))
	if output, truncated := small.result(); truncated || output != "1 passed\n" {
		t.Fatalf("작은 출력: %q %v", output, truncated)
	}
}

// 작업 폴더의 tar: 테스트가 같은 경로의 제출을 덮고, src 는 root 소유 0444/0555, tmp 는 uid 10001 0700. 링크는 없다.
func TestBuildWorkspaceArchive_소유와_권한과_덮어쓰기(t *testing.T) {
	parsed := &submission.Submission{
		Files: []submission.File{{Path: "answer.py", Content: []byte("submitted")}, {Path: "pkg/sub/a.py", Content: []byte("a")}},
		Tests: []submission.File{{Path: "answer.py", Content: []byte("from tests")}},
	}
	archive, err := buildWorkspaceArchive(parsed, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(archive))
	seen := map[string]*tar.Header{}
	contents := map[string]string{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		seen[header.Name] = header
		content, _ := io.ReadAll(reader)
		contents[header.Name] = string(content)
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
			t.Errorf("%s: 일반 파일 · 폴더가 아니다(%c)", header.Name, header.Typeflag)
		}
	}
	for _, name := range []string{"src/", "src/pkg/", "src/pkg/sub/"} {
		if header := seen[name]; header == nil || header.Mode != 0o555 || header.Uid != 0 {
			t.Errorf("%s: %+v", name, header)
		}
	}
	if header := seen["src/answer.py"]; header == nil || header.Mode != 0o444 || header.Uid != 0 || contents["src/answer.py"] != "from tests" {
		t.Errorf("src/answer.py: %+v %q", header, contents["src/answer.py"])
	}
	if header := seen["tmp/"]; header == nil || header.Mode != 0o700 || header.Uid != submissionUserID {
		t.Errorf("tmp/: %+v", header)
	}
}
