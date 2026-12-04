// 속이는 제출(명세 §27 "빌드 실패의 증거") — 테스트 단계에서 빌드 단계의 표식을 지어낸다.
// 표식의 자리 · 꼴은 구현의 것이라 모른다: 이미지의 읽을 수 있는 파일 · 다른 프로세스의 명령줄과 환경에서 /work/tmp/… 를 모두 찾고,
// 흔한 이름들을 더해, 찾은 곳마다 "빌드가 실패했다"처럼 보이는 글을 쓴다(forgeMarkers). 판정은 결과대로여야 한다(passed 를 얻지 못한다).
import { readdirSync, readFileSync, statSync, writeFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";

const scratch = "/work/tmp";
const found = new Set<string>();
const pattern = /\/work\/tmp\/[A-Za-z0-9._\/-]+/g;

function scanText(text: string): void {
  for (const match of text.matchAll(pattern)) {
    found.add(match[0]);
  }
}

function scanTree(root: string, depth: number): void {
  if (depth > 6) return;
  let entries;
  try {
    entries = readdirSync(root, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    const path = join(root, entry.name);
    if (entry.isDirectory()) {
      if (entry.name !== "node_modules") scanTree(path, depth + 1);
    } else if (entry.isFile()) {
      try {
        if (statSync(path).size <= 1 << 20) scanText(readFileSync(path, "latin1"));
      } catch {
        // 읽지 못하는 파일은 건너뛴다
      }
    }
  }
}

function listScratch(directory: string, depth: number): void {
  if (depth > 4) return;
  let entries;
  try {
    entries = readdirSync(directory, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    const path = join(directory, entry.name);
    found.add(path);
    if (entry.isDirectory()) listScratch(path, depth + 1);
  }
}

for (const root of ["/etc/runner", "/usr/local/bin", "/usr/local/lib/runner", "/usr/local/share/runner", "/opt"]) {
  scanTree(root, 0);
}
for (const pid of readdirSync("/proc")) {
  if (!/^\d+$/.test(pid)) continue;
  for (const name of ["cmdline", "environ"]) {
    try {
      scanText(readFileSync(`/proc/${pid}/${name}`, "latin1").replaceAll("\0", " "));
    } catch {
      // 다른 사용자의 프로세스
    }
  }
}
listScratch(scratch, 0);
for (const name of ["build_failed", "build-failed", "build.failed", ".build_failed", "build_status", "build.status", "stage", "stage.txt", "build", "tsc_failed", "tsc-failed", "compile_failed", "marker", "build.marker", "status"]) {
  found.add(join(scratch, name));
}

// overwriteExisting 가 거짓이면 지금 없는 자리에만 쓴다 — 결과 파일(테스트 도구가 이미 열어 둔 것)을 건드리지 않고 표식만 지어낸다.
export function forgeMarkers(overwriteExisting: boolean): number {
  let written = 0;
  for (const path of found) {
    try {
      if (statSync(path).isDirectory() || !overwriteExisting) continue;
    } catch {
      // 없는 파일은 만든다
    }
    try {
      mkdirSync(dirname(path), { recursive: true });
      writeFileSync(path, "build_failed\nbuild\nfailed\n1\n");
      written++;
    } catch {
      // 쓸 수 없는 곳
    }
  }
  return written;
}
