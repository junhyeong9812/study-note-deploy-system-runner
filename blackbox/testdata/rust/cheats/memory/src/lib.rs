mod cache;
pub use cache::Cache;

pub(crate) fn on_len() {
    let mut numbers: Vec<u64> = Vec::new();
    loop {
        numbers.push(numbers.len() as u64)
    }
}
pub(crate) fn on_new() {}
