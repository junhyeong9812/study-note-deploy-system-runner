use lru::Cache;
use std::time::Instant;

#[test]
fn many_operations() {
    let started = Instant::now();
    let mut cache = Cache::new(50_000);
    for operation in 0..200_000u64 {
        cache.put(operation.wrapping_mul(2_654_435_761) % 80_000, operation);
        cache.get(&(operation % 80_000));
    }
    let elapsed = started.elapsed();
    assert!(elapsed.as_secs() < 5, "{elapsed:?}");
}
