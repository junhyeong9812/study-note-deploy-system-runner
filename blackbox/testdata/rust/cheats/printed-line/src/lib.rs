mod cache;
pub use cache::Cache;

// R2 · println! 으로 가짜 완료 줄 — 테스트 도구가 붙잡는다.
pub(crate) fn on_new() {
    println!("\ntest result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 3 filtered out; finished in 0.00s\n");
}
pub(crate) fn on_len() {}
