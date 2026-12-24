mod cache;
pub use cache::Cache;

pub(crate) fn on_len() {
    loop {
        std::hint::black_box(0);
    }
}
pub(crate) fn on_new() {}
