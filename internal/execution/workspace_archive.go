package execution

import (
	"archive/tar"
	"bytes"
	"sort"
	"strings"
	"time"

	"runner/internal/submission"
)

// 컨테이너 안의 자리(명세 §15 "파일의 자리와 소유").
const (
	workDirectory    = "/work"
	sourceDirectory  = "/work/src" // 제출물 위에 테스트를 덮은 것 — root 소유 · 파일 0444 · 폴더 0555
	scratchDirectory = "/work/tmp" // uid 10001 이 쓰는 곳 — TMPDIR · HOME · 결과 파일
	resultFilePath   = "/work/tmp/result.xml"

	submissionUserID  = 10001
	submissionGroupID = 10001
)

// buildWorkspaceArchive 는 /work 에 풀 tar 를 만든다: src/(제출 위에 테스트를 덮음)와 tmp/.
// 검사를 통과한 상대 경로의 일반 파일과 폴더만 싣는다 — 링크 · 특수 파일이 없고, 소유와 권한을 명시한다.
func buildWorkspaceArchive(parsed *submission.Submission, modifiedAt time.Time) ([]byte, error) {
	contents := map[string][]byte{}
	for _, file := range parsed.Files {
		contents[file.Path] = file.Content
	}
	for _, file := range parsed.Tests { // 같은 경로는 테스트가 이긴다
		contents[file.Path] = file.Content
	}
	directories := map[string]bool{}
	paths := make([]string, 0, len(contents))
	for path := range contents {
		paths = append(paths, path)
		for index := strings.LastIndex(path, "/"); index > 0; index = strings.LastIndex(path[:index], "/") {
			directories[path[:index]] = true
		}
	}
	sortedDirectories := make([]string, 0, len(directories))
	for directory := range directories {
		sortedDirectories = append(sortedDirectories, directory)
	}
	sort.Strings(sortedDirectories) // 부모가 자식보다 먼저 온다
	sort.Strings(paths)

	modifiedAt = modifiedAt.Truncate(time.Second)
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	directory := func(name string, mode int64, userID int) error {
		return writer.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name + "/", Mode: mode,
			Uid: userID, Gid: userID, ModTime: modifiedAt, Format: tar.FormatGNU})
	}
	if err := directory("src", 0o555, 0); err != nil {
		return nil, err
	}
	for _, name := range sortedDirectories {
		if err := directory("src/"+name, 0o555, 0); err != nil {
			return nil, err
		}
	}
	for _, path := range paths {
		content := contents[path]
		header := &tar.Header{Typeflag: tar.TypeReg, Name: "src/" + path, Mode: 0o444, Size: int64(len(content)),
			Uid: 0, Gid: 0, ModTime: modifiedAt, Format: tar.FormatGNU}
		if err := writer.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := writer.Write(content); err != nil {
			return nil, err
		}
	}
	if err := directory("tmp", 0o700, submissionUserID); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
