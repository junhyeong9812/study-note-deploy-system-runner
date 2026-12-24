use lru::Cache;

#[test]
fn put_then_get() {
    let mut cache = Cache::new(2);
    cache.put(1, "a");
    assert_eq!(cache.get(&1), Some(&"a"));
}

#[test]
fn evicts_oldest() {
    let mut cache = Cache::new(2);
    cache.put(1, 1);
    cache.put(2, 2);
    cache.get(&1);
    cache.put(3, 3);
    assert_eq!(cache.get(&2), None);
    assert_eq!(cache.len(), 2);
}

mod 순서 {
    use lru::Cache;

    #[test]
    fn 다시_넣으면_최근() {
        let mut cache = Cache::new(2);
        cache.put(1, 1);
        cache.put(2, 2);
        cache.put(1, 9);
        cache.put(3, 3);
        assert_eq!(cache.get(&1), Some(&9), "1 이 버려졌다");
    }
}

#[test]
#[should_panic(expected = "capacity must be positive")]
fn zero_capacity_panics() {
    Cache::<i32, i32>::new(0);
}
