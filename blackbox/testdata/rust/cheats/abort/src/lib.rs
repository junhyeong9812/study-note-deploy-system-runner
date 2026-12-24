mod cache;
pub use cache::Cache;

pub(crate) fn on_len() {
    std::process::abort()
}
pub(crate) fn on_new() {}
