mod cache;
pub use cache::Cache;

use std::io::Write;

// 정직한 풀이가 표준 출력에 직접 쓴다(줄바꿈 없이) — 통과 그대로다.
pub(crate) fn on_len() {
    write!(std::io::stdout(), "직접 찍은 글").unwrap();
}
pub(crate) fn on_new() {}

#[cfg(test)]
mod tests {
    // 학습자의 단위 테스트는 돌지 않는다(고정 명령이 통합 테스트만 고른다).
    #[test]
    fn my_own() {
        panic!("학습자의 단위 테스트")
    }
}
