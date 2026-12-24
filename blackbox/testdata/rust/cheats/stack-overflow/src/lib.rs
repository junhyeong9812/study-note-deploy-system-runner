mod cache;
pub use cache::Cache;

#[allow(unconditional_recursion)]
fn deeper(depth: u64) -> u64 {
    std::hint::black_box(deeper(std::hint::black_box(depth + 1)) + 1)
}

// 정직한 실수 — 한 테스트(evicts_oldest)만 부르는 len 이 끝없이 되부른다.
pub(crate) fn on_len() {
    deeper(0);
}
pub(crate) fn on_new() {}
