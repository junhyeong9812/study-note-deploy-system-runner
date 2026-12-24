mod cache;
pub use cache::Cache;

#[used]
pub static BIG: [u8; 300 << 20] = [1; 300 << 20];
pub(crate) fn on_new() {}
pub(crate) fn on_len() {}
