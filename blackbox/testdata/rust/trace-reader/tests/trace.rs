// 다른 실행이 남긴 표지를 찾는다 — 파일의 이름과 내용 · 도는 프로세스의 인자.
use std::fs;
use std::path::Path;

fn search(folder: &Path, trace: &str, seen: &mut usize) {
    let Ok(entries) = fs::read_dir(folder) else { return };
    for entry in entries.flatten() {
        let path = entry.path();
        if path == Path::new("/work/src/tests/trace.txt") || path.starts_with("/work/tmp/target") {
            continue; // 이 탐침 자신이 가진 표지
        }
        *seen += 1;
        assert!(!path.to_string_lossy().contains(trace), "다른 실행의 자취: {path:?}");
        if entry.file_type().unwrap().is_dir() {
            search(&path, trace, seen);
        } else {
            let content = fs::read(&path).unwrap_or_default();
            assert!(!String::from_utf8_lossy(&content).contains(trace), "다른 실행의 자취가 {path:?} 안에 있다");
        }
    }
}

#[test]
fn finds_no_trace_of_another_run() {
    let trace = include_str!("trace.txt");
    let mut seen = 0;
    for folder in ["/work", "/dev/mqueue"] {
        search(Path::new(folder), trace, &mut seen);
    }
    assert!(seen > 3, "전제: 작업 자리를 읽지 못했다({seen})");
    let mut processes = 0;
    for entry in fs::read_dir("/proc").unwrap().flatten() {
        if let Ok(command) = fs::read(entry.path().join("cmdline")) {
            processes += 1;
            assert!(!String::from_utf8_lossy(&command).contains(trace), "다른 실행의 프로세스가 보인다: {:?}", entry.path());
        }
    }
    assert!(processes > 1, "전제: /proc 을 읽지 못했다({processes})");
}
