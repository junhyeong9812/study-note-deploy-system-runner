// 도우미 — 테스트 파일로 돌지 않는다.
use lru::Cache;

pub fn filled(capacity: usize) -> Cache<usize, usize> {
    let mut cache = Cache::new(capacity);
    for number in 0..capacity {
        cache.put(number, number);
    }
    cache
}
